//! Relation managers: the `relationManager:` schema of a form field, the
//! attached/available reads and the pivot writes.
//!
//! The Go adapter (`relation_repository.go`, `relation_controller.go`) is the
//! reference. Supported kinds:
//!
//! - `belongsToMany` / `morphToMany` - read through the pivot table (pivot
//!   columns come back as a `_pivot` object), plus `available` options,
//!   `attach`, `detach`, pivot `update` and `sync`;
//! - `hasMany` / `hasOne` / `morphMany` - read the children by foreign key
//!   (and morph type);
//! - `belongsTo` / `morphTo` - read the referenced row, and `attach`/`detach`
//!   write or clear the owner's foreign key / polymorphic pair.
//!
//! Everything else is rejected: creating, updating or deleting related records
//! through the manager is not implemented in this adapter yet.

use std::borrow::Cow;
use std::collections::{BTreeMap, BTreeSet};

use laravel::db::{Builder, Connection, Row, Selection, Value, Values, col};
use serde::{Deserialize, Serialize};
use serde_json::{Map, Value as Json};

use crate::form::bind_value;
use crate::query::{cell_to_json, cell_to_json_at, record_to_json};
use crate::schema::{Column, FieldSchema, Resource, is_valid_identifier};

/// Default number of rows a relation read returns.
pub const DEFAULT_RELATION_LIMIT: u32 = 50;
/// Cap on a `perPage` override of a relation read from the HTTP query.
pub const MAX_RELATION_LIMIT: u32 = 200;
/// Deepest page a relation request may address, keeping the offset far from
/// integer overflow (the Go adapter's clamp).
const MAX_RELATION_PAGE: u64 = 1_000_000;

/// One pivot column of a relation manager (`pivotFields:` in the schema).
///
/// The contract declares `FieldSchema[]`; this adapter only needs the column
/// name, the widget type (to decode stored JSON) and the widget flags.
#[derive(Debug, Clone, Serialize, Deserialize, Default, PartialEq)]
#[serde(rename_all = "camelCase")]
pub struct PivotField {
    #[serde(default)]
    pub name: String,
    #[serde(default, rename = "type")]
    pub field_type: String,
    #[serde(flatten)]
    pub extra: BTreeMap<String, Json>,
}

/// The `relationManager:` block of a form field (`RelationManagerSchema` in
/// `spec/inertia-contract.ts`).
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
#[serde(rename_all = "camelCase")]
pub struct RelationManager {
    #[serde(default)]
    pub kind: String,
    #[serde(default)]
    pub resource: Option<String>,
    #[serde(default)]
    pub model: Option<String>,
    #[serde(default)]
    pub related_table: String,
    #[serde(default)]
    pub label_field: Option<String>,
    #[serde(default)]
    pub value_field: Option<String>,
    #[serde(default)]
    pub foreign_key: Option<String>,
    #[serde(default)]
    pub pivot_table: String,
    #[serde(default)]
    pub pivot_foreign_key: String,
    #[serde(default)]
    pub pivot_related_key: String,
    #[serde(default)]
    pub pivot_fields: Vec<PivotField>,
    #[serde(default)]
    pub morph_name: Option<String>,
    #[serde(default)]
    pub columns: Vec<Column>,
    #[serde(default)]
    pub allow_create: Option<bool>,
    #[serde(default)]
    pub allow_detach: Option<bool>,
}

impl RelationManager {
    /// Parse the manager declared by a form field, if any.
    #[must_use]
    pub fn from_field(field: &FieldSchema) -> Option<Self> {
        field
            .extra
            .get("relationManager")
            .and_then(|value| serde_json::from_value(value.clone()).ok())
    }

    /// Whether the relation goes through a pivot table.
    #[must_use]
    pub fn is_pivot_kind(&self) -> bool {
        matches!(self.kind.as_str(), "belongsToMany" | "morphToMany")
    }

    /// Whether the relation is polymorphic.
    #[must_use]
    pub fn is_morph_kind(&self) -> bool {
        matches!(self.kind.as_str(), "morphMany" | "morphToMany")
    }

    /// The related column that identifies a row in the relation: `valueField`
    /// when it is a safe identifier, else `id`.
    #[must_use]
    pub fn related_key(&self) -> String {
        self.value_field
            .as_deref()
            .filter(|field| is_valid_identifier(field))
            .unwrap_or("id")
            .to_owned()
    }

    /// The related column shown in lists and attach pickers: `labelField`
    /// when it is a safe identifier, else `name`.
    #[must_use]
    pub fn related_label(&self) -> String {
        self.label_field
            .as_deref()
            .filter(|field| is_valid_identifier(field))
            .unwrap_or("name")
            .to_owned()
    }

    /// The owner column holding a `morphTo` id: the declared `foreignKey`, or
    /// `<morphName>_id`.
    #[must_use]
    pub fn morph_to_id_column(&self) -> Option<String> {
        if let Some(column) = self
            .foreign_key
            .as_deref()
            .filter(|c| is_valid_identifier(c))
        {
            return Some(column.to_owned());
        }
        self.morph_name
            .as_deref()
            .filter(|name| is_valid_identifier(name))
            .map(|name| format!("{name}_id"))
    }

    /// The owner column holding a `morphTo` type: `<morphName>_type`.
    #[must_use]
    pub fn morph_to_type_column(&self) -> Option<String> {
        self.morph_name
            .as_deref()
            .filter(|name| is_valid_identifier(name))
            .map(|name| format!("{name}_type"))
    }

    /// The morph type stored in the pivot/owner for rows of `owner`:
    /// the resource's `modelClass` (Laravel morph map value), else its key.
    #[must_use]
    pub fn owner_morph_type(&self, owner: &Resource) -> String {
        owner
            .extra
            .get("modelClass")
            .and_then(Json::as_str)
            .map_or_else(|| owner.resource.clone(), str::to_owned)
    }

    /// The morph type a `morphTo` owner row must carry to point at this
    /// manager's related rows: the related resource's `modelClass`, else the
    /// manager's `model`. `None` means unknown, and writes must refuse rather
    /// than store a half pair.
    #[must_use]
    pub fn morph_to_type_value(&self, related: Option<&Resource>) -> Option<String> {
        related
            .and_then(|resource| resource.extra.get("modelClass"))
            .and_then(Json::as_str)
            .map(str::to_owned)
            .or_else(|| self.model.clone())
    }
}

/// One relation-manager instance: the manager schema, its owner record and
/// the paging/search controls of one request.
#[derive(Debug, Clone)]
pub struct RelationContext {
    pub manager: RelationManager,
    pub owner: Resource,
    pub owner_id: String,
    /// The related resource schema when `manager.resource` resolves.
    pub related: Option<Resource>,
    /// Requested page size; `0` means [`DEFAULT_RELATION_LIMIT`].
    pub limit: u32,
    pub offset: u64,
    /// Case-insensitive substring filter for `available` (the UX's `q`).
    pub search: String,
    /// Disable paging for internal reads that must see every row (sync).
    pub all_rows: bool,
}

impl RelationContext {
    /// The effective SQL `LIMIT`/`OFFSET`; a `0` limit means unpaged.
    #[must_use]
    pub fn page(&self) -> (u64, u64) {
        if self.all_rows {
            return (0, 0);
        }
        let limit = if self.limit == 0 {
            DEFAULT_RELATION_LIMIT
        } else {
            self.limit
        }
        .min(MAX_RELATION_LIMIT);
        (u64::from(limit), self.offset)
    }

    /// The morph type of the owner rows, stored in pivot/owner type columns.
    #[must_use]
    pub fn owner_morph_type(&self) -> String {
        self.manager.owner_morph_type(&self.owner)
    }

    fn morph_to_type_value(&self) -> Option<String> {
        self.manager.morph_to_type_value(self.related.as_ref())
    }
}

/// Parse the relation paging/search controls from a raw query string.
///
/// `perPage` (default [`DEFAULT_RELATION_LIMIT`], capped by the repository at
/// [`MAX_RELATION_LIMIT`]), `page` (1-based, clamped), and `q` (falling back to
/// `search`), like the Go adapter's `relationPage`.
#[must_use]
pub fn parse_relation_page(raw: &str) -> (u32, u64, String) {
    let pairs: BTreeMap<String, String> = serde_urlencoded::from_str(raw).unwrap_or_default();

    let limit = pairs
        .get("perPage")
        .and_then(|value| value.parse::<i64>().ok())
        .filter(|limit| *limit > 0)
        .map_or(DEFAULT_RELATION_LIMIT, |limit| {
            u32::try_from(limit).unwrap_or(u32::MAX)
        });
    let page = pairs
        .get("page")
        .and_then(|value| value.parse::<i64>().ok())
        .unwrap_or(1)
        .clamp(1, MAX_RELATION_PAGE as i64) as u64;
    let offset = (page - 1) * u64::from(limit);

    let search = ["q", "search"]
        .iter()
        .filter_map(|key| pairs.get(*key))
        .map(|value| value.trim())
        .find(|value| !value.is_empty())
        .unwrap_or_default()
        .to_owned();

    (limit, offset, search)
}

/// The contract's `RelationManagerData`: attached records and attachable
/// options for one relation field.
#[derive(Debug, Clone, Serialize, Default, PartialEq)]
pub struct RelationData {
    pub attached: Vec<Json>,
    pub available: Vec<SelectOption>,
}

/// One option of an attach picker (`SelectOption` in the contract).
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct SelectOption {
    pub value: Json,
    pub label: String,
}

/// Read both sides of the relation: `attached` records and `available`
/// options.
pub async fn relation_data(
    connection: &Connection,
    context: &RelationContext,
) -> laravel::Result<RelationData> {
    Ok(RelationData {
        attached: related(connection, context).await?,
        available: available(connection, context).await?,
    })
}

fn invalid(message: impl Into<String>) -> laravel::Error {
    laravel::abort_with(400, format!("relation: {}", message.into()))
}

/// Check that the manager's SQL identifiers are safe to interpolate.
fn validate(context: &RelationContext) -> laravel::Result<()> {
    let manager = &context.manager;
    if !is_valid_identifier(&manager.related_table) {
        return Err(invalid(format!(
            "invalid relatedTable `{}`",
            manager.related_table
        )));
    }
    if manager.is_pivot_kind() {
        if !is_valid_identifier(&manager.pivot_table)
            || !is_valid_identifier(&manager.pivot_foreign_key)
            || !is_valid_identifier(&manager.pivot_related_key)
        {
            return Err(invalid("invalid pivot identifiers"));
        }
    } else if manager.kind == "morphTo" {
        let id_column = manager.morph_to_id_column().unwrap_or_default();
        if !is_valid_identifier(&id_column) || !is_valid_identifier(&context.owner.table) {
            return Err(invalid(
                "invalid morphTo identifiers (morphName is required)",
            ));
        }
    } else if !manager
        .foreign_key
        .as_deref()
        .is_some_and(is_valid_identifier)
    {
        return Err(invalid(format!(
            "invalid foreignKey `{}`",
            manager.foreign_key.as_deref().unwrap_or("")
        )));
    }
    if manager.is_morph_kind()
        && !manager
            .morph_name
            .as_deref()
            .is_some_and(is_valid_identifier)
    {
        return Err(invalid(format!(
            "invalid morphName `{}`",
            manager.morph_name.as_deref().unwrap_or("")
        )));
    }
    Ok(())
}

/// Bind a record id as the column's natural SQL type: an integer when it
/// parses as one, else text (a UUID key stays a string).
fn bind_id(id: &str) -> Value<'static> {
    match id.parse::<i64>() {
        Ok(number) => Value::BigInteger(Some(number)),
        Err(_) => Value::Text(Some(Cow::Owned(id.to_owned()))),
    }
}

fn null() -> Value<'static> {
    Value::Boolean(None)
}

fn bind_text(text: &str) -> Value<'static> {
    Value::Text(Some(Cow::Owned(text.to_owned())))
}

/// A JSON column value as a bindable expression, `NULL` for JSON null.
fn bind_json(value: Option<&Json>) -> Value<'static> {
    value.map_or_else(null, bind_value)
}

fn related_resource(context: &RelationContext) -> Resource {
    context.related.clone().unwrap_or_default()
}

fn rows_to_json(context: &RelationContext, rows: &[Row]) -> Vec<Json> {
    let resource = related_resource(context);
    rows.iter()
        .map(|row| record_to_json(row, &resource))
        .collect()
}

/// Append a parameterized `LIMIT`/`OFFSET`; a `0` limit leaves the query
/// untouched.
fn with_page(mut query: Builder, context: &RelationContext) -> Builder {
    let (limit, offset) = context.page();
    if limit > 0 {
        query = query.limit(limit).offset(offset);
    }
    query
}

/// Read the attached records of the relation.
pub async fn related(
    connection: &Connection,
    context: &RelationContext,
) -> laravel::Result<Vec<Json>> {
    validate(context)?;
    match context.manager.kind.as_str() {
        "belongsToMany" | "morphToMany" => related_pivot(connection, context).await,
        "hasMany" | "hasOne" | "morphMany" => related_children(connection, context).await,
        "belongsTo" => related_belongs_to(connection, context).await,
        "morphTo" => related_morph_to(connection, context).await,
        other => Err(invalid(format!("kind `{other}`: not implemented"))),
    }
}

async fn related_pivot(
    connection: &Connection,
    context: &RelationContext,
) -> laravel::Result<Vec<Json>> {
    let manager = &context.manager;
    let key = manager.related_key();

    let mut selections: Vec<Selection> = vec![col("r.*").into()];
    for field in &manager.pivot_fields {
        if is_valid_identifier(&field.name) {
            selections
                .push(col(format!("p.{}", field.name)).alias(format!("__pivot_{}", field.name)));
        }
    }

    let mut query = connection
        .table(format!("{} as r", manager.related_table))
        .join(
            format!("{} as p", manager.pivot_table),
            col(format!("p.{}", manager.pivot_related_key)).eq(col(format!("r.{key}"))),
        )
        .filter(col(format!("p.{}", manager.pivot_foreign_key)).eq(bind_id(&context.owner_id)))
        .select(selections);
    if manager.kind == "morphToMany"
        && let Some(morph) = manager.morph_name.as_deref()
    {
        query = query.filter(col(format!("p.{morph}_type")).eq(context.owner_morph_type()));
    }
    query = query
        .order_by(col(format!("r.{key}")).asc())
        .order_by(col("r.id").asc());

    let rows: Vec<Row> = with_page(query, context).into_query().select().await?;
    Ok(shape_pivot_rows(context, &rows))
}

/// Move the `__pivot_*` aliases into a `_pivot` object, decoding JSON-stored
/// pivot widgets back into arrays/objects.
fn shape_pivot_rows(context: &RelationContext, rows: &[Row]) -> Vec<Json> {
    let resource = related_resource(context);
    rows.iter()
        .map(|row| {
            let mut record = record_to_json(row, &resource);
            let Some(object) = record.as_object_mut() else {
                return record;
            };
            let mut pivot = Map::new();
            for field in &context.manager.pivot_fields {
                if !is_valid_identifier(&field.name) {
                    continue;
                }
                if let Some(value) = object.remove(&format!("__pivot_{}", field.name)) {
                    pivot.insert(field.name.clone(), decode_pivot_value(field, value));
                }
            }
            if !pivot.is_empty() {
                object.insert("_pivot".to_owned(), Json::Object(pivot));
            }
            record
        })
        .collect()
}

/// Decode one pivot column: a widget that stores arrays/objects keeps JSON
/// text in the column, and the UI expects the decoded value back.
fn decode_pivot_value(field: &PivotField, value: Json) -> Json {
    let Json::String(text) = &value else {
        return value;
    };
    if !pivot_stores_json(field) || text.is_empty() {
        return value;
    }
    serde_json::from_str(text).unwrap_or(value)
}

fn pivot_stores_json(field: &PivotField) -> bool {
    match field.field_type.as_str() {
        "repeater" | "nestedform" | "taglist" | "checkboxlist" | "balloon-selector" => true,
        "fileupload" => field
            .extra
            .get("mode")
            .and_then(Json::as_str)
            .is_some_and(|mode| mode.eq_ignore_ascii_case("multiple")),
        "relation" => json_flag(&field.extra, "multiple"),
        _ => false,
    }
}

fn json_flag(extra: &BTreeMap<String, Json>, name: &str) -> bool {
    extra.get(name).is_some_and(|value| match value {
        Json::Bool(flag) => *flag,
        Json::Number(number) => number.as_i64().is_some_and(|number| number != 0),
        Json::String(text) => matches!(
            text.trim().to_ascii_lowercase().as_str(),
            "1" | "true" | "yes" | "on"
        ),
        _ => false,
    })
}

async fn related_children(
    connection: &Connection,
    context: &RelationContext,
) -> laravel::Result<Vec<Json>> {
    let manager = &context.manager;
    let foreign_key = manager.foreign_key.as_deref().unwrap_or_default();

    let mut query = connection
        .table(format!("{} as r", manager.related_table))
        .filter(col(format!("r.{foreign_key}")).eq(bind_id(&context.owner_id)))
        .order_by(col("r.id").asc());
    if manager.kind == "morphMany"
        && let Some(morph) = manager.morph_name.as_deref()
    {
        query = query.filter(col(format!("r.{morph}_type")).eq(context.owner_morph_type()));
    }

    let rows: Vec<Row> = if manager.kind == "hasOne" {
        query.limit(1).into_query().select().await?
    } else {
        with_page(query, context).into_query().select().await?
    };
    Ok(rows_to_json(context, &rows))
}

/// Read one owner column as JSON, `None` when the owner row does not exist.
async fn owner_column(
    connection: &Connection,
    context: &RelationContext,
    column: &str,
) -> laravel::Result<Option<Json>> {
    let row = connection
        .table(context.owner.table.as_str())
        .filter(col("id").eq(bind_id(&context.owner_id)))
        .select([column])
        .into_query()
        .select_one()
        .await?;
    Ok(row.map(|row| cell_to_json(&row, column, None)))
}

async fn related_belongs_to(
    connection: &Connection,
    context: &RelationContext,
) -> laravel::Result<Vec<Json>> {
    let foreign_key = context.manager.foreign_key.as_deref().unwrap_or_default();
    let Some(value) = owner_column(connection, context, foreign_key).await? else {
        return Ok(Vec::new());
    };
    let Some(key) = json_as_bind(&value) else {
        return Ok(Vec::new());
    };
    let rows: Vec<Row> = connection
        .table(format!("{} as r", context.manager.related_table))
        .filter(col("r.id").eq(key))
        .limit(1)
        .into_query()
        .select()
        .await?;
    Ok(rows_to_json(context, &rows))
}

async fn related_morph_to(
    connection: &Connection,
    context: &RelationContext,
) -> laravel::Result<Vec<Json>> {
    let manager = &context.manager;
    let id_column = manager
        .morph_to_id_column()
        .ok_or_else(|| invalid("morphTo: morphName is required to address the id column"))?;
    let type_column = manager
        .morph_to_type_column()
        .ok_or_else(|| invalid("morphTo: morphName is required to address the type column"))?;
    let expected = context.morph_to_type_value().ok_or_else(|| {
        invalid("morphTo: unknown morph type: set relationManager.model or the related resource modelClass")
    })?;

    let row = connection
        .table(context.owner.table.as_str())
        .filter(col("id").eq(bind_id(&context.owner_id)))
        .select([id_column.as_str(), type_column.as_str()])
        .into_query()
        .select_one()
        .await?;
    let Some(row) = row else {
        return Ok(Vec::new());
    };
    let stored_type = cell_to_json(&row, &type_column, None);
    if stored_type.as_str() != Some(expected.as_str()) {
        return Ok(Vec::new());
    }
    let id = cell_to_json(&row, &id_column, None);
    let Some(key) = json_as_bind(&id) else {
        return Ok(Vec::new());
    };
    let rows: Vec<Row> = connection
        .table(format!("{} as r", manager.related_table))
        .filter(col("r.id").eq(key))
        .limit(1)
        .into_query()
        .select()
        .await?;
    Ok(rows_to_json(context, &rows))
}

/// A non-null JSON scalar as a bindable value.
fn json_as_bind(value: &Json) -> Option<Value<'static>> {
    match value {
        Json::Null => None,
        other => Some(bind_value(other)),
    }
}

/// Read the attachable options: rows of the related table that are not yet
/// attached through the pivot. Only pivot relations have options.
pub async fn available(
    connection: &Connection,
    context: &RelationContext,
) -> laravel::Result<Vec<SelectOption>> {
    validate(context)?;
    let manager = &context.manager;
    if !manager.is_pivot_kind() {
        return Ok(Vec::new());
    }
    let key = manager.related_key();
    let label = manager.related_label();

    let mut attached = connection
        .table(format!("{} as p", manager.pivot_table))
        .select([col(format!("p.{}", manager.pivot_related_key))])
        .filter(col(format!("p.{}", manager.pivot_foreign_key)).eq(bind_id(&context.owner_id)));
    if manager.kind == "morphToMany"
        && let Some(morph) = manager.morph_name.as_deref()
    {
        attached = attached.filter(col(format!("p.{morph}_type")).eq(context.owner_morph_type()));
    }

    let mut query = connection
        .table(format!("{} as r", manager.related_table))
        .filter(col(format!("r.{key}")).is_not_in(attached))
        .select([col(format!("r.{key}")), col(format!("r.{label}"))]);
    if !context.search.is_empty() {
        let pattern = format!("%{}%", context.search);
        query = query.filter(
            col(format!("r.{label}")).like(pattern.clone()) | col(format!("r.{key}")).like(pattern),
        );
    }
    query = query
        .order_by(col(format!("r.{label}")).asc())
        .order_by(col(format!("r.{key}")).asc())
        .order_by(col("r.id").asc());

    let rows: Vec<Row> = with_page(query, context).into_query().select().await?;
    Ok(rows
        .iter()
        .map(|row| {
            let value = cell_to_json_at(row, 0, None);
            let label = cell_to_json_at(row, 1, None);
            SelectOption {
                label: match &label {
                    Json::String(text) => text.clone(),
                    Json::Null => display_value(&value),
                    other => other.to_string(),
                },
                value,
            }
        })
        .collect())
}

fn display_value(value: &Json) -> String {
    match value {
        Json::String(text) => text.clone(),
        Json::Null => String::new(),
        other => other.to_string(),
    }
}

/// Attach every id or none: the loop runs in one transaction, so a later
/// failure rolls the earlier pivot rows back.
pub async fn attach_all(
    connection: &Connection,
    context: &RelationContext,
    ids: &[String],
    pivot: &Map<String, Json>,
) -> laravel::Result<()> {
    connection
        .transaction(async |_transaction| {
            for id in ids {
                attach(connection, context, id, pivot).await?;
            }
            Ok(())
        })
        .await
}

/// Attach one related record.
///
/// Pivot kinds insert a pivot row (pivot fields from `pivot`, missing ones
/// stored as `NULL`); `belongsTo` points the owner's foreign key at the record;
/// `morphTo` writes the owner's id/type pair. The type is required there:
/// writing an id without its type would corrupt the pair.
pub async fn attach(
    connection: &Connection,
    context: &RelationContext,
    related_id: &str,
    pivot: &Map<String, Json>,
) -> laravel::Result<()> {
    validate(context)?;
    if related_id.is_empty() {
        return Err(invalid("attach: related id required"));
    }
    let manager = &context.manager;
    match manager.kind.as_str() {
        "belongsTo" => {
            let foreign_key = manager.foreign_key.as_deref().unwrap_or_default();
            connection
                .table(context.owner.table.as_str())
                .filter(col("id").eq(bind_id(&context.owner_id)))
                .update(Values::new().set(foreign_key, bind_id(related_id)))
                .await?;
            Ok(())
        }
        "morphTo" => {
            let id_column = manager
                .morph_to_id_column()
                .ok_or_else(|| invalid("attach: invalid morphTo identifiers"))?;
            let type_column = manager
                .morph_to_type_column()
                .ok_or_else(|| invalid("attach: morphTo: morphName is required"))?;
            let morph_type = context.morph_to_type_value().ok_or_else(|| {
                invalid("attach: morphTo: unknown morph type: set relationManager.model or the related resource modelClass")
            })?;
            connection
                .table(context.owner.table.as_str())
                .filter(col("id").eq(bind_id(&context.owner_id)))
                .update(
                    Values::new()
                        .set(id_column, bind_id(related_id))
                        .set(type_column, bind_text(&morph_type)),
                )
                .await?;
            Ok(())
        }
        "belongsToMany" | "morphToMany" => {
            let mut values = Values::new()
                .set(
                    manager.pivot_foreign_key.clone(),
                    bind_id(&context.owner_id),
                )
                .set(manager.pivot_related_key.clone(), bind_id(related_id));
            if manager.kind == "morphToMany"
                && let Some(morph) = manager.morph_name.as_deref()
            {
                values = values.set(
                    format!("{morph}_type"),
                    bind_text(&context.owner_morph_type()),
                );
            }
            for field in &manager.pivot_fields {
                if is_valid_identifier(&field.name) {
                    values = values.set(field.name.clone(), bind_json(pivot.get(&field.name)));
                }
            }
            connection
                .table(manager.pivot_table.as_str())
                .insert(values)
                .await?;
            Ok(())
        }
        other => Err(invalid(format!("attach: kind `{other}` is not writable"))),
    }
}

/// Detach one related record: delete the pivot row, clear the owner's
/// foreign key (`belongsTo`) or polymorphic pair (`morphTo`).
pub async fn detach(
    connection: &Connection,
    context: &RelationContext,
    related_id: &str,
) -> laravel::Result<()> {
    validate(context)?;
    if related_id.is_empty() {
        return Err(invalid("detach: related id required"));
    }
    let manager = &context.manager;
    match manager.kind.as_str() {
        "belongsTo" => {
            let foreign_key = manager.foreign_key.as_deref().unwrap_or_default();
            connection
                .table(context.owner.table.as_str())
                .filter(col("id").eq(bind_id(&context.owner_id)))
                .update(Values::new().set(foreign_key, null()))
                .await?;
            Ok(())
        }
        "morphTo" => {
            let id_column = manager
                .morph_to_id_column()
                .ok_or_else(|| invalid("detach: invalid morphTo identifiers"))?;
            let mut values = Values::new().set(id_column, null());
            if let Some(type_column) = manager.morph_to_type_column() {
                values = values.set(type_column, null());
            }
            connection
                .table(context.owner.table.as_str())
                .filter(col("id").eq(bind_id(&context.owner_id)))
                .update(values)
                .await?;
            Ok(())
        }
        "belongsToMany" | "morphToMany" => {
            let mut query = connection
                .table(manager.pivot_table.as_str())
                .filter(col(&manager.pivot_foreign_key).eq(bind_id(&context.owner_id)))
                .filter(col(&manager.pivot_related_key).eq(bind_id(related_id)));
            if manager.kind == "morphToMany"
                && let Some(morph) = manager.morph_name.as_deref()
            {
                query = query.filter(col(format!("{morph}_type")).eq(context.owner_morph_type()));
            }
            query.delete().await?;
            Ok(())
        }
        other => Err(invalid(format!("detach: kind `{other}` is not writable"))),
    }
}

/// Update the whitelisted pivot columns of an already-attached row.
///
/// Only declared pivot fields present in `pivot` are written; an absent or
/// null column is skipped, never overwritten with `NULL`.
pub async fn update_pivot(
    connection: &Connection,
    context: &RelationContext,
    related_id: &str,
    pivot: &Map<String, Json>,
) -> laravel::Result<()> {
    validate(context)?;
    let manager = &context.manager;
    if !manager.is_pivot_kind() {
        return Err(invalid("update pivot: not a pivot relation"));
    }
    if related_id.is_empty() {
        return Err(invalid("update pivot: related id required"));
    }

    let mut values = Values::new();
    let mut count = 0;
    for field in &manager.pivot_fields {
        if !is_valid_identifier(&field.name) {
            continue;
        }
        let Some(value) = pivot.get(&field.name).filter(|value| !value.is_null()) else {
            continue;
        };
        values = values.set(field.name.clone(), bind_value(value));
        count += 1;
    }
    if count == 0 {
        return Ok(());
    }

    let mut query = connection
        .table(manager.pivot_table.as_str())
        .filter(col(&manager.pivot_foreign_key).eq(bind_id(&context.owner_id)))
        .filter(col(&manager.pivot_related_key).eq(bind_id(related_id)));
    if manager.kind == "morphToMany"
        && let Some(morph) = manager.morph_name.as_deref()
    {
        query = query.filter(col(format!("{morph}_type")).eq(context.owner_morph_type()));
    }
    query.update(values).await?;
    Ok(())
}

/// Make the attached set exactly `ids`: detach rows that are no longer
/// wanted, attach new ones and update the pivot of the ones that stay.
///
/// Runs in one transaction. The attached set is read unpaged: paging would
/// re-attach rows beyond the first page.
pub async fn sync(
    connection: &Connection,
    context: &RelationContext,
    ids: &[String],
    pivot: &BTreeMap<String, Map<String, Json>>,
) -> laravel::Result<()> {
    connection
        .transaction(async |_transaction| {
            let mut all = context.clone();
            all.all_rows = true;
            let current = related(connection, &all).await?;
            let key = context.manager.related_key();
            let have: BTreeSet<String> = current
                .iter()
                .filter_map(|record| record.get(&key))
                .map(json_id)
                .filter(|id| !id.is_empty())
                .collect();

            let empty = Map::new();
            let mut wanted = BTreeSet::new();
            for id in ids {
                if !wanted.insert(id.clone()) {
                    continue;
                }
                let pivot = pivot.get(id).unwrap_or(&empty);
                if have.contains(id) {
                    update_pivot(connection, context, id, pivot).await?;
                } else {
                    attach(connection, context, id, pivot).await?;
                }
            }
            for id in have.difference(&wanted) {
                detach(connection, context, id).await?;
            }
            Ok(())
        })
        .await
}

/// One related id value as text, for set comparisons.
fn json_id(value: &Json) -> String {
    match value {
        Json::String(text) => text.clone(),
        Json::Null => String::new(),
        other => other.to_string(),
    }
}

#[cfg(test)]
mod tests {
    use laravel::config::database::{ConnectionConfig, Database};
    use laravel::db::DatabaseManager;

    use super::*;

    fn parse_manager(yaml: &str) -> RelationManager {
        let field: FieldSchema = serde_yaml_ng::from_str(yaml).unwrap();
        RelationManager::from_field(&field).expect("relation manager")
    }

    fn pivot_manager() -> RelationManager {
        parse_manager(
            r#"
type: relation
relationManager:
  kind: belongsToMany
  relatedTable: tags
  labelField: name
  valueField: id
  pivotTable: todo_tag
  pivotForeignKey: todo_id
  pivotRelatedKey: tag_id
  pivotFields:
    - { name: amount, type: number }
"#,
        )
    }

    fn owner() -> Resource {
        Resource {
            resource: "todos".into(),
            table: "todos".into(),
            label: "Todos".into(),
            ..Resource::default()
        }
    }

    fn context(manager: RelationManager) -> RelationContext {
        RelationContext {
            manager,
            owner: owner(),
            owner_id: "10".into(),
            related: None,
            limit: 0,
            offset: 0,
            search: String::new(),
            all_rows: false,
        }
    }

    async fn connection() -> Connection {
        let connection = DatabaseManager::new(&Database::default(), "/tmp")
            .connect(ConnectionConfig::new("sqlite::memory:"))
            .unwrap();
        for statement in [
            "CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT)",
            "CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, amount INTEGER, UNIQUE(todo_id, tag_id))",
            "INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South'), (3, 'East')",
            "INSERT INTO todo_tag (todo_id, tag_id, amount) VALUES (10, 1, 5)",
        ] {
            connection.query(statement).statement().await.unwrap();
        }
        connection
    }

    async fn pivot_amount(connection: &Connection, tag: i64) -> Option<i64> {
        connection
            .table("todo_tag")
            .filter(col("todo_id").eq(10))
            .filter(col("tag_id").eq(tag))
            .value::<i64>("amount")
            .await
            .unwrap()
    }

    async fn pivot_rows(connection: &Connection, tag: i64) -> u64 {
        connection
            .table("todo_tag")
            .filter(col("todo_id").eq(10))
            .filter(col("tag_id").eq(tag))
            .count()
            .await
            .unwrap()
    }

    #[test]
    fn relation_page_matches_the_go_adapter() {
        assert_eq!(
            parse_relation_page(""),
            (DEFAULT_RELATION_LIMIT, 0, String::new())
        );
        assert_eq!(
            parse_relation_page("perPage=10&page=3"),
            (10, 20, String::new())
        );
        assert_eq!(
            parse_relation_page("perPage=-1&page=-2"),
            (DEFAULT_RELATION_LIMIT, 0, String::new())
        );
        assert_eq!(
            parse_relation_page("perPage=abc&page=xyz"),
            (DEFAULT_RELATION_LIMIT, 0, String::new())
        );
        assert_eq!(
            parse_relation_page("q=%20beta%20"),
            (DEFAULT_RELATION_LIMIT, 0, "beta".to_owned())
        );
        assert_eq!(
            parse_relation_page("search=gamma"),
            (DEFAULT_RELATION_LIMIT, 0, "gamma".to_owned())
        );
        assert_eq!(
            parse_relation_page("q=one&search=two").2,
            "one",
            "q wins over search"
        );
    }

    #[test]
    fn manager_defaults_follow_the_go_adapter() {
        let has_many = parse_manager(
            "type: relation\nrelationManager:\n  kind: hasMany\n  foreignKey: todo_id\n",
        );
        assert_eq!(has_many.related_key(), "id");
        assert_eq!(has_many.related_label(), "name");

        let morph = parse_manager(
            "type: relation\nrelationManager:\n  kind: morphTo\n  relatedTable: posts\n  morphName: subject\n",
        );
        assert_eq!(morph.morph_to_id_column().as_deref(), Some("subject_id"));
        assert_eq!(
            morph.morph_to_type_column().as_deref(),
            Some("subject_type")
        );

        let mut owner_with_class = owner();
        owner_with_class
            .extra
            .insert("modelClass".into(), Json::from("App\\Todo"));
        assert_eq!(morph.owner_morph_type(&owner_with_class), "App\\Todo");
        assert_eq!(morph.owner_morph_type(&owner()), "todos");
        assert_eq!(
            morph.morph_to_type_value(None).as_deref(),
            None,
            "unknown type refuses writes"
        );
        let mut related = Resource::default();
        related
            .extra
            .insert("modelClass".into(), Json::from("App\\Post"));
        assert_eq!(
            morph.morph_to_type_value(Some(&related)).as_deref(),
            Some("App\\Post")
        );
    }

    #[test]
    fn context_page_defaults_and_caps() {
        let mut context = context(pivot_manager());
        assert_eq!(context.page(), (50, 0));
        context.limit = 5;
        context.offset = 10;
        assert_eq!(context.page(), (5, 10));
        context.limit = 10_000;
        assert_eq!(context.page(), (200, 10), "capped at the maximum");
        context.all_rows = true;
        assert_eq!(context.page(), (0, 0), "internal reads are unpaged");
    }

    #[tokio::test]
    async fn sync_attaches_detaches_and_updates_the_pivot() {
        let connection = connection().await;
        let context = context(pivot_manager());

        let mut pivot = BTreeMap::new();
        pivot.insert(
            "2".to_owned(),
            serde_json::json!({ "amount": 7 })
                .as_object()
                .unwrap()
                .clone(),
        );
        sync(
            &connection,
            &context,
            &["2".to_owned(), "3".to_owned()],
            &pivot,
        )
        .await
        .unwrap();

        assert_eq!(pivot_amount(&connection, 1).await, None, "1 detached");
        assert_eq!(pivot_rows(&connection, 1).await, 0, "1 detached");
        assert_eq!(pivot_amount(&connection, 2).await, Some(7), "2 attached");
        assert_eq!(pivot_rows(&connection, 3).await, 1, "3 attached");
        assert_eq!(
            pivot_amount(&connection, 3).await,
            None,
            "with a NULL pivot"
        );

        let mut pivot = BTreeMap::new();
        pivot.insert(
            "2".to_owned(),
            serde_json::json!({ "amount": 9 })
                .as_object()
                .unwrap()
                .clone(),
        );
        sync(&connection, &context, &["2".to_owned()], &pivot)
            .await
            .unwrap();
        assert_eq!(pivot_amount(&connection, 2).await, Some(9), "pivot updated");
        assert_eq!(pivot_rows(&connection, 3).await, 0, "3 detached");
    }

    #[tokio::test]
    async fn attach_all_rolls_back_on_a_later_failure() {
        let connection = connection().await;
        let context = context(pivot_manager());
        // (10, 1) already exists: the second insert fails and the first must
        // roll back with it.
        let result = attach_all(
            &connection,
            &context,
            &["2".to_owned(), "1".to_owned()],
            &Map::new(),
        )
        .await;
        assert!(result.is_err(), "the duplicate pivot row fails");
        let attached: u64 = connection
            .table("todo_tag")
            .filter(col("tag_id").eq(2))
            .count()
            .await
            .unwrap();
        assert_eq!(attached, 0, "the earlier attach was rolled back");
    }
}
