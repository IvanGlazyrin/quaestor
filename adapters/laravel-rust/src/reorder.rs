//! Record reordering (RISK_REGISTER R38): the Quaestor port of October's
//! `ReorderController` behavior for the `Sortable` trait.
//!
//! A resource opts in with `list.reorder: true` (and optionally
//! `list.reorderColumn`, default `sort_order`). The UI renders up/down
//! controls and posts to `POST {base}/{resource}/reorder`. Accepted bodies (a
//! JSON object or url-encoded form):
//!
//! - `{"ids": [...]}` - the new order of the listed records; their current
//!   sort values are permuted (October's `setSortableOrder` semantics computed
//!   server-side), so records on other pages keep their values;
//! - `{"record_ids": [...], "sort_orders": [...]}` - October's
//!   `october.reorder.js` wire format: each record is written the posted sort
//!   value;
//! - `{"id": 7, "position": 3}` - move one record to the absolute 1-based rank
//!   in the reorder column order.
//!
//! `ids` wins when several forms are present. The response is the JSON
//! envelope `{"ok": true, "ids": [...]}` (the resulting order), or an Inertia
//! redirect back to the list.
//!
//! The read runs inside the transaction that writes (with a row lock where the
//! dialect supports it), so the planned values cannot change between planning
//! and saving. When the sort values of the moved records are not distinct
//! (duplicates or NULL - a never-initialized column), the whole table is
//! renumbered along the desired order instead of permuting equal values into a
//! no-op.

use std::collections::{BTreeMap, BTreeSet};
use std::fmt;
use std::sync::Arc;

use laravel::db::{self, Connection, Row, Value, Values, col};
use laravel::http::{Json as JsonResponse, Redirect, Request, Response, StatusCode};
use serde::Serialize;
use serde_json::{Map, Value as Json};

use crate::Admin;
use crate::handlers::{is_inertia, request_data, require, resource};
use crate::query::cell_to_json;
use crate::schema::{Resource, is_valid_identifier};

/// The sort column used when a resource enables reordering without naming one
/// - October's `Sortable` trait default.
pub const DEFAULT_REORDER_COLUMN: &str = "sort_order";

/// One record's id and current sort value. `valid` is false when the column is
/// NULL or not an integer.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SortOrderEntry {
    pub id: String,
    pub order: Option<i64>,
    pub valid: bool,
}

/// One sort value to write.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SortOrderUpdate {
    pub id: String,
    pub order: i64,
}

/// What kind of reorder error it is; the HTTP mapping lives in
/// [`ReorderError::status`].
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ReorderErrorKind {
    /// Malformed request: wrong shape, duplicate ids, a length mismatch or an
    /// out-of-range position (`400`).
    Invalid,
    /// An id that does not exist in the resource table (`404`).
    NotFound,
    /// The adapter cannot persist an order (`501`).
    Unsupported,
}

/// An error while parsing or planning a reorder.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ReorderError {
    kind: ReorderErrorKind,
    message: String,
}

impl ReorderError {
    fn new(kind: ReorderErrorKind, message: impl Into<String>) -> Self {
        Self {
            kind,
            message: message.into(),
        }
    }

    /// A malformed request, with the detail appended like the Go adapter.
    #[must_use]
    pub fn invalid(detail: impl AsRef<str>) -> Self {
        Self::new(
            ReorderErrorKind::Invalid,
            format!("invalid reorder request: {}", detail.as_ref()),
        )
    }

    /// An id that is not in the resource table.
    #[must_use]
    pub fn not_found(id: &str) -> Self {
        Self::new(
            ReorderErrorKind::NotFound,
            format!("reorder record not found: id \"{id}\""),
        )
    }

    /// The repository cannot persist an order.
    #[must_use]
    pub fn unsupported() -> Self {
        Self::new(
            ReorderErrorKind::Unsupported,
            "repository does not support reordering",
        )
    }

    /// The kind of error.
    #[must_use]
    pub fn kind(&self) -> ReorderErrorKind {
        self.kind
    }

    /// The HTTP status for this error.
    #[must_use]
    pub fn status(&self) -> StatusCode {
        match self.kind {
            ReorderErrorKind::Invalid => StatusCode::BAD_REQUEST,
            ReorderErrorKind::NotFound => StatusCode::NOT_FOUND,
            ReorderErrorKind::Unsupported => StatusCode::NOT_IMPLEMENTED,
        }
    }

    /// The message.
    #[must_use]
    pub fn message(&self) -> &str {
        &self.message
    }
}

impl fmt::Display for ReorderError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.message)
    }
}

impl std::error::Error for ReorderError {}

/// One parsed reorder payload.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum ReorderRequest {
    /// `{"ids": [...]}`: new order of the listed records.
    Ids(Vec<String>),
    /// `{"id": 7, "position": 3}`: move one record to a 1-based rank.
    Position { id: String, position: i64 },
    /// `{"record_ids": [...], "sort_orders": [...]}`: October's wire form.
    October { ids: Vec<String>, orders: Vec<i64> },
}

/// Read a body key in both plain and PHP-style array form (`ids` / `ids[]`),
/// so a url-encoded jQuery post (`ids[]=1&ids[]=2`) works like a JSON one.
fn body_field<'a>(body: &'a Map<String, Json>, name: &str) -> Option<&'a Json> {
    body.get(name).filter(|value| !value.is_null()).or_else(|| {
        body.get(&format!("{name}[]"))
            .filter(|value| !value.is_null())
    })
}

/// Parse one reorder body by precedence: `ids`, then
/// `record_ids`+`sort_orders`, then `id`+`position`.
///
/// # Errors
///
/// A [`ReorderError`] of kind [`ReorderErrorKind::Invalid`] for a malformed
/// payload.
pub fn parse_reorder_request(body: &Map<String, Json>) -> Result<ReorderRequest, ReorderError> {
    if let Some(raw) = body_field(body, "ids") {
        return Ok(ReorderRequest::Ids(string_list(raw)?));
    }

    if let Some(raw_ids) = body_field(body, "record_ids") {
        let ids = string_list(raw_ids)?;
        let Some(raw_orders) = body_field(body, "sort_orders") else {
            return Err(ReorderError::invalid("record_ids requires sort_orders"));
        };
        let orders = int_list(raw_orders)?;
        if ids.len() != orders.len() {
            return Err(ReorderError::invalid(
                "record_ids and sort_orders length mismatch",
            ));
        }
        return Ok(ReorderRequest::October { ids, orders });
    }

    if let Some(raw_id) = body.get("id").filter(|value| !value.is_null()) {
        let Some(raw_position) = body.get("position") else {
            return Err(ReorderError::invalid("id requires position"));
        };
        let Some(position) = int_value(raw_position) else {
            return Err(ReorderError::invalid("position must be an integer"));
        };
        let Some(id) = id_value(raw_id) else {
            return Err(ReorderError::invalid("id must be a string or an integer"));
        };
        return Ok(ReorderRequest::Position { id, position });
    }

    Err(ReorderError::invalid(
        "expected ids, record_ids+sort_orders or id+position",
    ))
}

/// An id list from a JSON array: every item a non-empty id, no duplicates, at
/// least one.
fn string_list(raw: &Json) -> Result<Vec<String>, ReorderError> {
    let Json::Array(items) = raw else {
        return Err(ReorderError::invalid("ids must be a list"));
    };
    if items.is_empty() {
        return Err(ReorderError::invalid("ids must not be empty"));
    }
    let mut out = Vec::with_capacity(items.len());
    let mut seen = BTreeSet::new();
    for item in items {
        let Some(id) = id_value(item) else {
            return Err(ReorderError::invalid(format!(
                "invalid id {}",
                describe(item)
            )));
        };
        if !seen.insert(id.clone()) {
            return Err(ReorderError::invalid(format!("duplicate id \"{id}\"")));
        }
        out.push(id);
    }
    Ok(out)
}

/// A sort-order list from a JSON array.
fn int_list(raw: &Json) -> Result<Vec<i64>, ReorderError> {
    let Json::Array(items) = raw else {
        return Err(ReorderError::invalid("sort_orders must be a list"));
    };
    items
        .iter()
        .map(|item| {
            int_value(item).ok_or_else(|| {
                ReorderError::invalid(format!("sort order {} is not an integer", describe(item)))
            })
        })
        .collect()
}

/// One id from a JSON value: a non-empty string or an integral number.
///
/// Anything else (a bool, an object, a fractional number) is not an id -
/// stringifying it would silently address another record (`true` would become
/// `"1"`).
fn id_value(value: &Json) -> Option<String> {
    match value {
        Json::String(text) if !text.is_empty() => Some(text.clone()),
        Json::Number(number) => number_int(number).map(|number| number.to_string()),
        _ => None,
    }
}

/// One integer from a JSON value: a number, or a numeric string (jQuery form
/// posts send everything as text).
fn int_value(value: &Json) -> Option<i64> {
    match value {
        Json::Number(number) => number_int(number),
        Json::String(text) => text.trim().parse().ok(),
        _ => None,
    }
}

/// An integral JSON number as `i64`, within the exact-integer range of a
/// double (like the Go adapter).
fn number_int(number: &serde_json::Number) -> Option<i64> {
    if let Some(int) = number.as_i64() {
        return Some(int);
    }
    let float = number.as_f64()?;
    if float.is_finite() && float.fract() == 0.0 && float.abs() <= 9_007_199_254_740_992.0 {
        Some(float as i64)
    } else {
        None
    }
}

/// A human-readable form of an untrusted value for an error message.
fn describe(value: &Json) -> String {
    match value {
        Json::Null => "null".to_owned(),
        Json::Bool(flag) => flag.to_string(),
        Json::Number(number) => number.to_string(),
        Json::String(text) => text.clone(),
        Json::Array(_) => "array".to_owned(),
        Json::Object(_) => "object".to_owned(),
    }
}

/// Turn one parsed request into the sort writes and the resulting id order,
/// against the entries read inside the transaction.
///
/// # Errors
///
/// A [`ReorderError`] when the request names unknown ids
/// ([`ReorderErrorKind::NotFound`]) or a position is out of range
/// ([`ReorderErrorKind::Invalid`]).
pub fn plan_reorder(
    request: &ReorderRequest,
    entries: &[SortOrderEntry],
) -> Result<(Vec<SortOrderUpdate>, Vec<String>), ReorderError> {
    match request {
        ReorderRequest::Ids(ids) => {
            let targets = known_targets(entries, ids)?;
            Ok((assign_sort_orders(entries, &targets, ids), ids.clone()))
        }
        ReorderRequest::Position { id, position } => {
            let updates = plan_position(entries, id, *position)?;
            let ids = updates.iter().map(|update| update.id.clone()).collect();
            Ok((updates, ids))
        }
        ReorderRequest::October { ids, orders } => {
            let updates = plan_october(entries, ids, orders)?;
            Ok((updates, ids.clone()))
        }
    }
}

/// The set of requested ids, erroring on the first one the table does not have.
fn known_targets(
    entries: &[SortOrderEntry],
    ids: &[String],
) -> Result<BTreeSet<String>, ReorderError> {
    let known: BTreeSet<&str> = entries.iter().map(|entry| entry.id.as_str()).collect();
    let mut targets = BTreeSet::new();
    for id in ids {
        if !known.contains(id.as_str()) {
            return Err(ReorderError::not_found(id));
        }
        targets.insert(id.clone());
    }
    Ok(targets)
}

/// The writes for the position form: the record moves to the 1-based rank among
/// every record, then the existing values are reassigned to the new sequence.
fn plan_position(
    entries: &[SortOrderEntry],
    id: &str,
    position: i64,
) -> Result<Vec<SortOrderUpdate>, ReorderError> {
    let count = entries.len();
    if position < 1 || position > count as i64 {
        return Err(ReorderError::invalid(format!(
            "position {position} out of range 1..{count}"
        )));
    }
    let index = entries
        .iter()
        .position(|entry| entry.id == id)
        .ok_or_else(|| ReorderError::not_found(id))?;
    let mut sequence: Vec<String> = entries
        .iter()
        .enumerate()
        .filter(|(other, _)| *other != index)
        .map(|(_, entry)| entry.id.clone())
        .collect();
    sequence.insert((position - 1) as usize, id.to_owned());
    let targets: BTreeSet<String> = entries.iter().map(|entry| entry.id.clone()).collect();
    Ok(assign_sort_orders(entries, &targets, &sequence))
}

/// The writes for October's wire form: the posted sort values are written
/// as-is (the client owns them, like `setSortableOrder`).
fn plan_october(
    entries: &[SortOrderEntry],
    ids: &[String],
    orders: &[i64],
) -> Result<Vec<SortOrderUpdate>, ReorderError> {
    let known: BTreeSet<&str> = entries.iter().map(|entry| entry.id.as_str()).collect();
    let mut updates = Vec::with_capacity(ids.len());
    for (id, order) in ids.iter().zip(orders) {
        if !known.contains(id.as_str()) {
            return Err(ReorderError::not_found(id));
        }
        updates.push(SortOrderUpdate {
            id: id.clone(),
            order: *order,
        });
    }
    Ok(updates)
}

/// Distribute the current sort values of the target records over `sequence`.
///
/// When those values are distinct they are simply permuted: a move swaps
/// values instead of renumbering the page, so records on other pages keep
/// theirs. When they are not distinct (duplicates or NULL), permuting equal
/// values would be a no-op, so the whole table is renumbered along the desired
/// global order instead ([`renumber_sort_orders`]).
fn assign_sort_orders(
    entries: &[SortOrderEntry],
    targets: &BTreeSet<String>,
    sequence: &[String],
) -> Vec<SortOrderUpdate> {
    let mut values = Vec::new();
    let mut all_valid = true;
    for entry in entries {
        if !targets.contains(&entry.id) {
            continue;
        }
        match (entry.valid, entry.order) {
            (true, Some(order)) => values.push(order),
            _ => all_valid = false,
        }
    }
    if all_valid && values.len() == sequence.len() && all_distinct(&values) {
        return sequence
            .iter()
            .cloned()
            .zip(values)
            .map(|(id, order)| SortOrderUpdate { id, order })
            .collect();
    }
    renumber_sort_orders(entries, targets, sequence)
}

/// Assign consecutive values to the whole table in the desired global order:
/// the entries order with the target records replaced by `sequence` in place.
/// Records outside the request keep their relative order, and only values that
/// actually change are written. One reorder normalizes a duplicated/NULL
/// column; every later move then takes the permutation path.
fn renumber_sort_orders(
    entries: &[SortOrderEntry],
    targets: &BTreeSet<String>,
    sequence: &[String],
) -> Vec<SortOrderUpdate> {
    let mut desired = Vec::with_capacity(entries.len());
    let mut next = 0;
    for entry in entries {
        if targets.contains(&entry.id) && next < sequence.len() {
            desired.push(sequence[next].clone());
            next += 1;
            continue;
        }
        desired.push(entry.id.clone());
    }

    let current: BTreeMap<&str, &SortOrderEntry> = entries
        .iter()
        .map(|entry| (entry.id.as_str(), entry))
        .collect();
    let mut updates = Vec::with_capacity(entries.len());
    for (rank, id) in desired.iter().enumerate() {
        let order = rank as i64;
        let unchanged = current
            .get(id.as_str())
            .is_some_and(|entry| entry.valid && entry.order == Some(order));
        if !unchanged {
            updates.push(SortOrderUpdate {
                id: id.clone(),
                order,
            });
        }
    }
    updates
}

fn all_distinct(values: &[i64]) -> bool {
    let mut seen = BTreeSet::new();
    values.iter().all(|value| seen.insert(*value))
}

/// The JSON envelope of the endpoint.
#[derive(Debug, Serialize)]
struct ReorderEnvelope {
    ok: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    ids: Option<Vec<String>>,
    #[serde(skip_serializing_if = "Option::is_none")]
    error: Option<String>,
}

/// `POST {base}/{resource}/reorder`: validate the requested order against the
/// resource's records and persist the new sort values in one transaction.
///
/// Requires `manage` and `modelUpdate`. A resource that did not opt in
/// answers `400`; a bad body `400`/`413`; unknown ids `404`; a failing write
/// `500` (the transaction rolls everything back).
pub(crate) async fn reorder(
    admin: Arc<Admin>,
    name: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require(&admin, |admin| {
        admin.can("manage", &resource) && admin.can_model("update", &resource)
    })?;

    let Some(column) = reorder_column(&resource) else {
        return Ok(error_response(
            StatusCode::BAD_REQUEST,
            "reorder is not enabled for this resource",
        ));
    };
    if !is_valid_identifier(&column) {
        return Ok(error_response(
            StatusCode::INTERNAL_SERVER_ERROR,
            "invalid reorder column",
        ));
    }

    let body = match request_data(&request) {
        Ok(body) => body,
        Err(message) => {
            return Ok(error_response(StatusCode::BAD_REQUEST, &message));
        }
    };
    let parsed = match parse_reorder_request(&body) {
        Ok(parsed) => parsed,
        Err(error) => return Ok(error_response(error.status(), error.message())),
    };

    // The schema loader has no database access: the column is checked on the
    // request instead of at load time.
    let connection = db::default_connection()?;
    match connection
        .schema()
        .has_column(resource.table.clone(), column.clone())
        .await
    {
        Ok(true) => {}
        Ok(false) => {
            return Ok(error_response(
                StatusCode::INTERNAL_SERVER_ERROR,
                &format!(
                    "reorder column \"{column}\" does not exist in table \"{}\"",
                    resource.table
                ),
            ));
        }
        Err(error) => {
            return Ok(error_response(
                StatusCode::INTERNAL_SERVER_ERROR,
                &format!("reorder column is not available: {error}"),
            ));
        }
    }

    let table = resource.table.clone();
    let outcome = connection
        .transaction(async |_transaction| {
            let entries = read_entries(&connection, &table, &column).await?;
            let (updates, ids) = match plan_reorder(&parsed, &entries) {
                Ok(planned) => planned,
                Err(error) => return Ok(Err(error)),
            };
            for update in &updates {
                connection
                    .table(table.as_str())
                    .filter(col("id").eq(id_expr(&update.id)))
                    .update(Values::new().set(column.as_str(), update.order))
                    .await?;
            }
            Ok(Ok(ids))
        })
        .await;

    match outcome {
        Err(error) => {
            eprintln!("[quaestor] reorder `{name}` failed: {error}");
            let message = if admin.loader().is_dev() {
                format!("reorder failed: {error}")
            } else {
                "reorder failed".to_owned()
            };
            Ok(error_response(StatusCode::INTERNAL_SERVER_ERROR, &message))
        }
        Ok(Err(error)) => Ok(error_response(error.status(), error.message())),
        Ok(Ok(ids)) => write_ok(&admin, &resource, &request, &ids),
    }
}

/// The reorder column of a resource that opted in: `list.reorderColumn` or
/// the default. `None` when `list.reorder` is off.
#[must_use]
pub fn reorder_column(resource: &Resource) -> Option<String> {
    let list = resource.list.as_ref().filter(|list| list.reorder)?;
    Some(
        list.reorder_column
            .as_deref()
            .filter(|column| !column.is_empty())
            .unwrap_or(DEFAULT_REORDER_COLUMN)
            .to_owned(),
    )
}

/// Every record ordered by the sort column (ties by id), with its current
/// value. Runs inside the reorder transaction, where `lock_for_update` locks
/// the rows on dialects that have row locks (SQLite serializes writers
/// instead).
async fn read_entries(
    connection: &Connection,
    table: &str,
    column: &str,
) -> laravel::Result<Vec<SortOrderEntry>> {
    let rows: Vec<Row> = connection
        .table(table)
        .order_by(col(column).asc())
        .order_by(col("id").asc())
        .lock_for_update()
        .into_query()
        .select()
        .await?;
    Ok(rows.iter().map(|row| entry_from_row(row, column)).collect())
}

fn entry_from_row(row: &Row, column: &str) -> SortOrderEntry {
    let order = int_value(&cell_to_json(row, column, None));
    SortOrderEntry {
        id: id_from_json(cell_to_json(row, "id", None)),
        order,
        valid: order.is_some(),
    }
}

/// A database id as text: integer or text primary keys both stay addressable.
fn id_from_json(value: Json) -> String {
    match value {
        Json::String(text) => text,
        Json::Number(number) => number.to_string(),
        Json::Bool(flag) => if flag { "1" } else { "0" }.to_owned(),
        _ => String::new(),
    }
}

/// Bind an id for a `WHERE id = ?`: numeric ids as integers (so a numeric
/// column compares in every database), anything else as text.
fn id_expr(id: &str) -> Value<'static> {
    match id.parse::<i64>() {
        Ok(number) => Value::BigInteger(Some(number)),
        Err(_) => Value::Text(Some(std::borrow::Cow::Owned(id.to_owned()))),
    }
}

/// The successful answer: an Inertia request is redirected back to the list
/// (with a flash), anything else gets the JSON envelope with the resulting
/// order.
fn write_ok(
    admin: &Admin,
    resource: &Resource,
    request: &Request,
    ids: &[String],
) -> laravel::Result<Response> {
    if is_inertia(request) {
        laravel::inertia::flash("success", "Порядок сохранён.")?;
        return Ok(Response::new(
            Redirect::to(admin.resource_url(resource)).status(303),
        ));
    }
    Ok(Response::new(JsonResponse(ReorderEnvelope {
        ok: true,
        ids: Some(ids.to_vec()),
        error: None,
    })))
}

/// The JSON error envelope of the endpoint.
fn error_response(status: StatusCode, message: &str) -> Response {
    Response::new(JsonResponse(ReorderEnvelope {
        ok: false,
        ids: None,
        error: Some(message.to_owned()),
    }))
    .with_status(status)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn entries(values: &[(i64, Option<i64>)]) -> Vec<SortOrderEntry> {
        values
            .iter()
            .map(|(id, order)| SortOrderEntry {
                id: id.to_string(),
                order: *order,
                valid: order.is_some(),
            })
            .collect()
    }

    fn body(value: Json) -> Map<String, Json> {
        value.as_object().unwrap().clone()
    }

    fn plan(payload: Json, entries: &[SortOrderEntry]) -> (Vec<String>, Vec<(String, i64)>) {
        let request = parse_reorder_request(&body(payload)).unwrap();
        let (updates, ids) = plan_reorder(&request, entries).unwrap();
        (
            ids,
            updates
                .into_iter()
                .map(|update| (update.id, update.order))
                .collect(),
        )
    }

    #[test]
    fn parses_the_three_forms_by_precedence() {
        let request = parse_reorder_request(&body(json!({"ids": [3, 1, 2]}))).unwrap();
        assert_eq!(
            request,
            ReorderRequest::Ids(vec!["3".into(), "1".into(), "2".into()])
        );
        // ids wins when several forms are present.
        let request =
            parse_reorder_request(&body(json!({"ids": [1], "id": 2, "position": 1}))).unwrap();
        assert_eq!(request, ReorderRequest::Ids(vec!["1".into()]));

        let request =
            parse_reorder_request(&body(json!({"record_ids": ["1"], "sort_orders": ["7"]})))
                .unwrap();
        assert_eq!(
            request,
            ReorderRequest::October {
                ids: vec!["1".into()],
                orders: vec![7]
            }
        );

        let request = parse_reorder_request(&body(json!({"id": 7, "position": 3}))).unwrap();
        assert_eq!(
            request,
            ReorderRequest::Position {
                id: "7".into(),
                position: 3
            }
        );
    }

    #[test]
    fn rejects_malformed_forms() {
        for bad in [
            json!({}),
            json!({"ids": []}),
            json!({"ids": [1, 1]}),
            json!({"ids": [true]}),
            json!({"ids": [1.5]}),
            json!({"ids": [{"id": 1}]}),
            json!({"record_ids": [1]}),
            json!({"record_ids": [1], "sort_orders": ["x"]}),
            json!({"record_ids": [1, 2], "sort_orders": [1]}),
            json!({"id": 1}),
            json!({"id": true, "position": 1}),
            json!({"id": 1, "position": "x"}),
        ] {
            let error = parse_reorder_request(&body(bad.clone())).unwrap_err();
            assert_eq!(error.kind(), ReorderErrorKind::Invalid, "{bad}: {error}");
            assert_eq!(error.status(), StatusCode::BAD_REQUEST);
        }
    }

    #[test]
    fn accepts_integral_floats_and_numeric_strings() {
        let request = parse_reorder_request(&body(json!({"ids": [1.0, "2"]}))).unwrap();
        assert_eq!(request, ReorderRequest::Ids(vec!["1".into(), "2".into()]));
    }

    #[test]
    fn ids_form_permutes_the_values() {
        let entries = entries(&[(1, Some(1)), (2, Some(2)), (3, Some(3))]);
        let (ids, updates) = plan(json!({"ids": [3, 1, 2]}), &entries);
        assert_eq!(ids, vec!["3", "1", "2"]);
        assert_eq!(
            updates,
            vec![
                ("3".to_owned(), 1),
                ("1".to_owned(), 2),
                ("2".to_owned(), 3)
            ]
        );
    }

    #[test]
    fn ids_form_renumbers_when_values_are_not_distinct() {
        let entries = entries(&[(1, Some(0)), (2, Some(0)), (3, Some(0))]);
        let (_, updates) = plan(json!({"ids": [2, 1]}), &entries);
        // The first moved record already sits at rank 0, so only the changed
        // values are written.
        assert_eq!(updates, vec![("1".to_owned(), 1), ("3".to_owned(), 2)]);
    }

    #[test]
    fn ids_form_renumbers_around_null_values() {
        let entries = entries(&[(1, None), (2, Some(5)), (3, Some(9))]);
        let (_, updates) = plan(json!({"ids": [3, 1]}), &entries);
        assert_eq!(
            updates,
            vec![
                ("3".to_owned(), 0),
                ("2".to_owned(), 1),
                ("1".to_owned(), 2)
            ]
        );
    }

    #[test]
    fn position_form_moves_one_record() {
        let entries = entries(&[(1, Some(1)), (2, Some(2)), (3, Some(3))]);
        let (ids, updates) = plan(json!({"id": 3, "position": 1}), &entries);
        assert_eq!(ids, vec!["3", "1", "2"]);
        assert_eq!(
            updates,
            vec![
                ("3".to_owned(), 1),
                ("1".to_owned(), 2),
                ("2".to_owned(), 3)
            ]
        );

        let error = plan_reorder(
            &parse_reorder_request(&body(json!({"id": 1, "position": 4}))).unwrap(),
            &entries,
        )
        .unwrap_err();
        assert_eq!(error.kind(), ReorderErrorKind::Invalid);

        let error = plan_reorder(
            &parse_reorder_request(&body(json!({"id": 999, "position": 1}))).unwrap(),
            &entries,
        )
        .unwrap_err();
        assert_eq!(error.kind(), ReorderErrorKind::NotFound);
        assert_eq!(error.status(), StatusCode::NOT_FOUND);
    }

    #[test]
    fn october_form_writes_the_values_as_is() {
        let entries = entries(&[(1, Some(1)), (2, Some(2)), (3, Some(3))]);
        let (ids, updates) = plan(
            json!({"record_ids": [3, 2, 1], "sort_orders": [10, 20, 30]}),
            &entries,
        );
        assert_eq!(ids, vec!["3", "2", "1"]);
        assert_eq!(
            updates,
            vec![
                ("3".to_owned(), 10),
                ("2".to_owned(), 20),
                ("1".to_owned(), 30)
            ]
        );
    }

    #[test]
    fn unknown_ids_are_not_found() {
        let entries = entries(&[(1, Some(1))]);
        for bad in [
            json!({"ids": [2]}),
            json!({"id": 2, "position": 1}),
            json!({"record_ids": [2], "sort_orders": [1]}),
        ] {
            let request = parse_reorder_request(&body(bad.clone())).unwrap();
            let error = plan_reorder(&request, &entries).unwrap_err();
            assert_eq!(error.kind(), ReorderErrorKind::NotFound, "{bad}");
        }
    }
}
