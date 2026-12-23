//! CSV import/export for list views, opt-in via `list.importable` /
//! `list.exportable`.
//!
//! - `GET {base}/{resource}/export` streams the current list selection
//!   (filters/search/sort) as UTF-8 CSV with a BOM, up to ten thousand rows.
//! - `POST {base}/{resource}/import` reads a CSV from the multipart field
//!   `file` or the raw body, whitelists the header against the writable form
//!   columns, validates each row with the form rules and inserts it. It
//!   answers `{imported, skipped, errors?}`.
//!
//! Formula-like cells are neutralized on export (`=`, `+`, `@`, `|`, `%` and
//! non-numeric `-` get a leading apostrophe), so a spreadsheet does not
//! execute them.

use std::collections::{BTreeMap, BTreeSet};
use std::sync::Arc;
use std::time::{SystemTime, UNIX_EPOCH};

use laravel::db::{self, Row};
use laravel::http::{Json, Request, Response, StatusCode, UploadedFile};
use serde::Serialize;
use serde_json::{Map, Value};

use crate::Admin;
use crate::form::{SaveMode, flatten_fields, is_data_field, to_db_values, writable_values};
use crate::handlers::{apply_readonly_defaults, require, resource};
use crate::query::{ListQuery, apply, record_to_json};
use crate::schema::{Column, Resource, is_valid_identifier};
use crate::validation::validate_form;

/// Export cap: one CSV holds at most this many records.
pub const MAX_EXPORT_ROWS: u32 = 10_000;
/// Import cap: rows beyond this are not imported.
pub const MAX_IMPORT_ROWS: usize = 10_000;
/// Import body cap (10 MB).
pub const MAX_IMPORT_BYTES: u64 = 10 << 20;
/// Import errors are capped in the response.
pub const MAX_ERRORS: usize = 20;

/// The JSON response of a CSV import.
#[derive(Debug, Default, Serialize)]
struct ImportResult {
    imported: u64,
    skipped: u64,
    #[serde(skip_serializing_if = "Option::is_none")]
    errors: Option<Vec<String>>,
}

impl ImportResult {
    /// Record one error, keeping the response small.
    fn push_error(&mut self, message: String) {
        let errors = self.errors.get_or_insert_with(Vec::new);
        if errors.len() < MAX_ERRORS {
            errors.push(message);
        }
    }
}

/// `GET {base}/{resource}/export`: the current list selection as CSV.
///
/// Requires `view` and `modelView`; a resource without `list.exportable`
/// answers `404`. The header is the declared visible list columns (or the
/// sorted keys of the first row), the body the same rows the list page would
/// show, up to [`MAX_EXPORT_ROWS`].
pub(crate) async fn export(
    admin: Arc<Admin>,
    name: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require(&admin, |admin| admin.can_view(&resource))?;
    if !resource.list.as_ref().is_some_and(|list| list.exportable) {
        return Err(laravel::abort(404));
    }

    let mut query = ListQuery::parse(
        request.uri().query().unwrap_or_default(),
        &resource,
        admin.per_page_cap(),
    );
    query.page = 1;
    query.per_page = MAX_EXPORT_ROWS;

    let connection = db::default_connection()?;
    let rows: Vec<Row> = apply(&connection, &resource, &query)
        .for_page(1, u64::from(MAX_EXPORT_ROWS))
        .into_query()
        .select()
        .await?;
    let records: Vec<Value> = rows
        .iter()
        .map(|row| record_to_json(row, &resource))
        .collect();

    let columns = export_columns(&resource, &records);
    let mut csv = String::new();
    // BOM keeps Excel from mangling UTF-8 (e.g. Cyrillic) values.
    csv.push('\u{FEFF}');
    csv.push_str(&csv_line(&columns));
    for record in &records {
        let fields: Vec<String> = columns
            .iter()
            .map(|column| csv_value(&row_value(record, column)))
            .collect();
        csv.push_str(&csv_line(&fields));
    }

    let filename = format!("{}-{}.csv", resource.resource, timestamp());
    Ok(Response::new(csv)
        .with_header("content-type", "text/csv; charset=utf-8")
        .with_header(
            "content-disposition",
            format!("attachment; filename=\"{filename}\""),
        ))
}

/// The one-file multipart form of `POST /admin/{resource}/import`.
#[derive(serde::Deserialize, laravel::validation::Validate)]
#[validate(anyone)]
struct ImportForm {
    #[validate(required, file)]
    file: UploadedFile,
}

/// `POST {base}/{resource}/import`: read a CSV, validate each row and insert it.
///
/// Requires `manage` and `modelCreate`; a resource without `list.importable`
/// answers `404`. The source is the multipart field `file` or the raw body,
/// capped at [`MAX_IMPORT_BYTES`] (the framework's own body limit applies
/// first). The header is whitelisted against the form's writable columns;
/// unknown columns are ignored, empty rows are skipped, and a row that fails
/// validation or saving is skipped with an error message.
pub(crate) async fn import(
    admin: Arc<Admin>,
    name: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require(&admin, |admin| {
        admin.can("manage", &resource) && admin.can_model("create", &resource)
    })?;
    if !resource.list.as_ref().is_some_and(|list| list.importable) {
        return Err(laravel::abort(404));
    }

    if let Some(declared) = request
        .header("content-length")
        .and_then(|value| value.trim().parse::<u64>().ok())
        && declared > MAX_IMPORT_BYTES
    {
        return Ok(import_error(
            StatusCode::PAYLOAD_TOO_LARGE,
            "request body too large",
        ));
    }

    let multipart = request.header("content-type").is_some_and(|content_type| {
        content_type
            .trim_start()
            .to_ascii_lowercase()
            .starts_with("multipart/form-data")
    });
    let content: Vec<u8> = if multipart {
        let form: ImportForm = request.validate().await?;
        if form.file.size() > MAX_IMPORT_BYTES {
            return Ok(import_error(
                StatusCode::PAYLOAD_TOO_LARGE,
                "request body too large",
            ));
        }
        form.file.bytes().await.map_err(|error| {
            laravel::abort_with(StatusCode::BAD_REQUEST, format!("file: {error}"))
        })?
    } else {
        request
            .content()
            .map(|bytes| bytes.to_vec())
            .unwrap_or_default()
    };
    if content.len() as u64 > MAX_IMPORT_BYTES {
        return Ok(import_error(
            StatusCode::PAYLOAD_TOO_LARGE,
            "request body too large",
        ));
    }

    let text = String::from_utf8_lossy(&content);
    let mut rows = match parse_csv(&text) {
        Ok(rows) => rows,
        Err(error) => {
            return Ok(import_error(
                StatusCode::BAD_REQUEST,
                &format!("invalid CSV: {error}"),
            ));
        }
    };
    if rows.is_empty() {
        return Ok(import_error(StatusCode::BAD_REQUEST, "empty CSV"));
    }
    let header = rows.remove(0);

    // Header columns are matched against the write whitelist, so imported
    // values are not silently dropped by the insert.
    let allowed = importable_fields(&resource);
    let mut index: Vec<(usize, String)> = Vec::new();
    for (position, raw) in header.iter().enumerate() {
        let mut name = raw.trim();
        if position == 0 {
            name = name.trim_start_matches('\u{FEFF}');
        }
        if allowed.contains(name) {
            index.push((position, name.to_owned()));
        }
    }
    if index.is_empty() {
        return Ok(import_error(
            StatusCode::BAD_REQUEST,
            "no importable columns in CSV header",
        ));
    }

    let connection = db::default_connection()?;
    let mut result = ImportResult::default();
    for (offset, row) in rows.iter().enumerate() {
        let row_number = offset + 2;
        if row_number - 1 > MAX_IMPORT_ROWS {
            result.push_error(format!("row limit {MAX_IMPORT_ROWS} reached"));
            break;
        }
        // A blank line is not a record.
        if row.len() == 1 && row[0].is_empty() {
            continue;
        }
        let mut data = Map::new();
        for (position, name) in &index {
            if let Some(value) = row.get(*position).filter(|value| !value.is_empty()) {
                data.insert(name.clone(), Value::String(value.clone()));
            }
        }
        if data.is_empty() {
            result.skipped += 1;
            continue;
        }
        let errors = validate_form(
            resource.form.as_ref(),
            &data,
            SaveMode::Create,
            None,
            Some(&connection),
        )
        .await?;
        if !errors.is_empty() {
            result.skipped += 1;
            result.push_error(format!("row {row_number}: {}", validation_message(&errors)));
            continue;
        }
        let mut values = writable_values(&resource, &data, SaveMode::Create);
        apply_readonly_defaults(&connection, &resource, &mut values).await;
        if values.is_empty() {
            result.skipped += 1;
            result.push_error(format!("row {row_number}: nothing to insert"));
            continue;
        }
        match connection
            .table(resource.table.as_str())
            .insert(to_db_values(&values))
            .await
        {
            Ok(_) => result.imported += 1,
            Err(error) => {
                // Never echo SQL/bindings back: the row message is generic,
                // the details go to the log.
                eprintln!("[quaestor] import `{name}` row {row_number} failed: {error}");
                result.skipped += 1;
                result.push_error(format!("row {row_number}: save failed"));
            }
        }
    }

    Ok(Response::new(Json(result)))
}

/// A `400`/`413` import answer with a single error.
fn import_error(status: StatusCode, message: &str) -> Response {
    Response::new(Json(ImportResult {
        imported: 0,
        skipped: 0,
        errors: Some(vec![message.to_owned()]),
    }))
    .with_status(status)
}

/// The CSV column whitelist: the form's writable columns, mirroring the write
/// path so imported values are not silently dropped by the insert.
fn importable_fields(resource: &Resource) -> BTreeSet<String> {
    let mut out = BTreeSet::new();
    for (name, field) in flatten_fields(resource.form.as_ref()) {
        if field.extra.contains_key("relationManager") || !is_data_field(&field) {
            continue;
        }
        if is_valid_identifier(&name) {
            out.insert(name);
        }
    }
    out
}

/// Export columns: declared visible list columns, then the sorted keys of the
/// first row when none are declared.
fn export_columns(resource: &Resource, rows: &[Value]) -> Vec<String> {
    let mut columns = Vec::new();
    let mut seen = BTreeSet::new();
    if let Some(list) = &resource.list {
        for column in &list.columns {
            if column.name.is_empty() || column_invisible(column) {
                continue;
            }
            if seen.insert(column.name.clone()) {
                columns.push(column.name.clone());
            }
        }
    }
    if columns.is_empty()
        && let Some(Value::Object(first)) = rows.first()
    {
        columns = first.keys().cloned().collect();
        columns.sort();
    }
    columns
}

/// Whether a list column is declared invisible (`invisible: true`).
fn column_invisible(column: &Column) -> bool {
    flag(column.extra.get("invisible"))
}

/// A boolean schema flag (`true`/`1`/`"true"`/`"1"` all count).
fn flag(value: Option<&Value>) -> bool {
    match value {
        Some(Value::Bool(flag)) => *flag,
        Some(Value::Number(number)) => number.as_i64().is_some_and(|number| number != 0),
        Some(Value::String(text)) => matches!(
            text.trim().to_ascii_lowercase().as_str(),
            "1" | "true" | "yes" | "on"
        ),
        _ => false,
    }
}

/// Resolve a dot-path against a record.
fn row_value(row: &Value, path: &str) -> Value {
    let mut current = row;
    for part in path.split('.') {
        match current.get(part) {
            Some(next) => current = next,
            None => return Value::Null,
        }
    }
    current.clone()
}

/// One CSV cell: null empty, booleans `1`/`0`, structured values as JSON, and
/// every text neutralized against spreadsheet formula injection.
fn csv_value(value: &Value) -> String {
    match value {
        Value::Null => String::new(),
        Value::Bool(flag) => if *flag { "1" } else { "0" }.to_owned(),
        Value::String(text) => csv_safe(text),
        Value::Number(number) => csv_safe(&number.to_string()),
        Value::Array(_) | Value::Object(_) => csv_safe(&value.to_string()),
    }
}

/// Neutralize spreadsheet formula injection: `=`, `+`, `@`, `|`, `%` (and
/// tab/CR prefixes) get a leading apostrophe; `-` only when the value is not a
/// number.
///
/// Excel and Sheets ignore leading whitespace and a BOM before a formula, so
/// the first meaningful character is probed but the original value is
/// prefixed.
#[must_use]
pub fn csv_safe(value: &str) -> String {
    if value.is_empty() {
        return String::new();
    }
    if value.starts_with(['\t', '\r']) {
        return format!("'{value}");
    }
    let probe = value.trim_start_matches([' ', '\t', '\r', '\n', '\u{FEFF}', '\0']);
    if probe.is_empty() {
        return value.to_owned();
    }
    match probe.chars().next().unwrap_or_default() {
        '=' | '+' | '@' | '|' | '%' => format!("'{value}"),
        '-' => {
            if probe.trim().parse::<f64>().is_err() {
                format!("'{value}")
            } else {
                value.to_owned()
            }
        }
        _ => value.to_owned(),
    }
}

/// One CSV line: fields escaped per RFC 4180, terminated by `\n`.
fn csv_line(fields: &[String]) -> String {
    let mut line = fields
        .iter()
        .map(|field| csv_field(field))
        .collect::<Vec<_>>()
        .join(",");
    line.push('\n');
    line
}

/// One CSV field: quoted when it holds a comma, quote, CR or LF.
fn csv_field(field: &str) -> String {
    if field.contains([',', '"', '\n', '\r']) {
        format!("\"{}\"", field.replace('"', "\"\""))
    } else {
        field.to_owned()
    }
}

/// Parse CSV text (RFC 4180): comma-separated fields, quoted fields with
/// doubled quotes and embedded commas/newlines, LF or CRLF line endings.
///
/// Blank lines become a single empty field; the import loop skips them.
///
/// # Errors
///
/// An unterminated quoted field.
pub fn parse_csv(input: &str) -> Result<Vec<Vec<String>>, String> {
    let mut rows = Vec::new();
    let mut record: Vec<String> = Vec::new();
    let mut field = String::new();
    let mut in_quotes = false;
    let mut started = false;
    let mut chars = input.chars().peekable();

    while let Some(character) = chars.next() {
        if in_quotes {
            match character {
                '"' => {
                    if chars.peek() == Some(&'"') {
                        chars.next();
                        field.push('"');
                    } else {
                        in_quotes = false;
                    }
                }
                other => field.push(other),
            }
            continue;
        }
        match character {
            '"' if field.is_empty() => {
                in_quotes = true;
                started = true;
            }
            ',' => {
                record.push(std::mem::take(&mut field));
                started = true;
            }
            '\r' | '\n' => {
                if character == '\r' && chars.peek() == Some(&'\n') {
                    chars.next();
                }
                record.push(std::mem::take(&mut field));
                rows.push(std::mem::take(&mut record));
                started = false;
            }
            other => {
                field.push(other);
                started = true;
            }
        }
    }
    if in_quotes {
        return Err("unterminated quoted field".to_owned());
    }
    if started || !field.is_empty() || !record.is_empty() {
        record.push(field);
        rows.push(record);
    }
    Ok(rows)
}

/// Format validation errors as `field: message, message; field: ...`.
fn validation_message(errors: &BTreeMap<String, Vec<String>>) -> String {
    errors
        .iter()
        .map(|(field, messages)| format!("{field}: {}", messages.join(", ")))
        .collect::<Vec<_>>()
        .join("; ")
}

/// The export file name suffix: the current UTC time as `YYYYMMDD-HHMMSS`
/// (no date dependency).
fn timestamp() -> String {
    let seconds = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|duration| duration.as_secs())
        .unwrap_or_default();
    let days = (seconds / 86_400) as i64;
    let remaining = seconds % 86_400;
    let (year, month, day) = civil_from_days(days);
    format!(
        "{year:04}{month:02}{day:02}-{:02}{:02}{:02}",
        remaining / 3600,
        (remaining % 3600) / 60,
        remaining % 60
    )
}

/// Days since 1970-01-01 to a civil date (Howard Hinnant's algorithm).
fn civil_from_days(days: i64) -> (i64, u32, u32) {
    let z = days + 719_468;
    let era = if z >= 0 { z } else { z - 146_096 } / 146_097;
    let doe = (z - era * 146_097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
    let year = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let day = (doy - (153 * mp + 2) / 5 + 1) as u32;
    let month = if mp < 10 { mp + 3 } else { mp - 9 } as u32;
    (if month <= 2 { year + 1 } else { year }, month, day)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn csv_safe_neutralizes_formulas() {
        assert_eq!(csv_safe(""), "");
        assert_eq!(csv_safe("plain"), "plain");
        assert_eq!(csv_safe("Первый"), "Первый");
        for formula in ["=SUM(A1:A2)", "+1", "@cmd", "|x", "%x"] {
            assert_eq!(csv_safe(formula), format!("'{formula}"), "{formula}");
        }
        // Leading whitespace/BOM does not hide a formula, the original is kept.
        assert_eq!(csv_safe("  =1+1"), "'  =1+1");
        assert_eq!(csv_safe("\u{FEFF}=1+1"), "'\u{FEFF}=1+1");
        assert_eq!(csv_safe("\t=1+1"), "'\t=1+1");
        assert_eq!(csv_safe("\r=1+1"), "'\r=1+1");
        // A minus is only a formula when the value is not a number.
        assert_eq!(csv_safe("-42"), "-42");
        assert_eq!(csv_safe("-4.2e3"), "-4.2e3");
        assert_eq!(csv_safe("-cmd"), "'-cmd");
        assert_eq!(csv_safe("   "), "   ");
    }

    #[test]
    fn csv_values_render_scalars_and_structures() {
        assert_eq!(csv_value(&Value::Null), "");
        assert_eq!(csv_value(&json!(true)), "1");
        assert_eq!(csv_value(&json!(false)), "0");
        assert_eq!(csv_value(&json!(7)), "7");
        assert_eq!(csv_value(&json!("x")), "x");
        assert_eq!(csv_value(&json!("=x")), "'=x");
        assert_eq!(csv_value(&json!([1, 2])), "[1,2]");
        assert_eq!(csv_value(&json!({"a": 1})), "{\"a\":1}");
    }

    #[test]
    fn csv_lines_quote_only_when_needed() {
        assert_eq!(csv_line(&["a".into(), "b".into()]), "a,b\n");
        assert_eq!(
            csv_line(&["a,b".into(), "q\"q".into()]),
            "\"a,b\",\"q\"\"q\"\n"
        );
        assert_eq!(csv_line(&["line\nbreak".into()]), "\"line\nbreak\"\n");
        assert_eq!(csv_line(&[]), "\n");
    }

    #[test]
    fn parses_quoted_and_plain_rows() {
        let rows = parse_csv("id,title\r\n1,Первый\r\n2,\"Second, with comma\"\r\n").unwrap();
        assert_eq!(
            rows,
            vec![
                vec!["id".to_owned(), "title".to_owned()],
                vec!["1".to_owned(), "Первый".to_owned()],
                vec!["2".to_owned(), "Second, with comma".to_owned()],
            ]
        );

        // A quoted field keeps its newline and doubled quotes.
        let rows = parse_csv("a\n\"line1\nline2\"\n\"say \"\"hi\"\"\"\n").unwrap();
        assert_eq!(
            rows,
            vec![
                vec!["a".to_owned()],
                vec!["line1\nline2".to_owned()],
                vec!["say \"hi\"".to_owned()],
            ]
        );

        // No trailing newline, empty fields and blank lines.
        let rows = parse_csv("a,b,\n\n1,,2").unwrap();
        assert_eq!(
            rows,
            vec![
                vec!["a".to_owned(), "b".to_owned(), String::new()],
                vec![String::new()],
                vec!["1".to_owned(), String::new(), "2".to_owned()],
            ]
        );
    }

    #[test]
    fn unterminated_quotes_are_an_error() {
        assert!(parse_csv("a\n\"unterminated").is_err());
    }

    #[test]
    fn resolves_dot_paths_against_records() {
        let record = json!({"id": 1, "project": {"name": "Alpha"}});
        assert_eq!(row_value(&record, "id"), json!(1));
        assert_eq!(row_value(&record, "project.name"), json!("Alpha"));
        assert_eq!(row_value(&record, "project.missing"), Value::Null);
        assert_eq!(row_value(&record, "id.deeper"), Value::Null);
    }

    #[test]
    fn export_columns_prefer_visible_declared_columns() {
        let resource: Resource = serde_yaml_ng::from_str(
            r#"
resource: posts
table: posts
label: Posts
list:
  columns:
    - { name: id }
    - { name: secret, invisible: true }
    - { name: title }
    - { name: title }
"#,
        )
        .unwrap();
        assert_eq!(
            export_columns(&resource, &[json!({"title": "x", "id": 1})]),
            vec!["id".to_owned(), "title".to_owned()]
        );

        let bare: Resource =
            serde_yaml_ng::from_str("resource: posts\ntable: posts\nlabel: Posts").unwrap();
        assert_eq!(
            export_columns(&bare, &[json!({"b": 2, "a": 1})]),
            vec!["a".to_owned(), "b".to_owned()],
            "falls back to the sorted keys of the first row"
        );
        assert!(export_columns(&bare, &[]).is_empty());
    }

    #[test]
    fn importable_fields_follow_the_write_whitelist() {
        let resource: Resource = serde_yaml_ng::from_str(
            r#"
resource: posts
table: posts
label: Posts
form:
  fields:
    title: { type: text }
    slug: { type: text, readonly: true }
    body: { type: textarea }
    ignored: { type: section }
    tags:
      type: relation
      relationManager: { kind: belongsToMany }
"#,
        )
        .unwrap();
        let allowed = importable_fields(&resource);
        assert!(allowed.contains("title"));
        assert!(allowed.contains("body"));
        assert!(!allowed.contains("slug"), "readonly is not writable");
        assert!(!allowed.contains("ignored"), "display widget");
        assert!(!allowed.contains("tags"), "relation manager");
    }

    #[test]
    fn timestamps_are_utc_calendar_dates() {
        assert_eq!(civil_from_days(0), (1970, 1, 1));
        assert_eq!(civil_from_days(19_723), (2024, 1, 1));
        assert_eq!(civil_from_days(-1), (1969, 12, 31));
        let stamp = timestamp();
        assert_eq!(stamp.len(), 15, "{stamp}");
        assert_eq!(&stamp[8..9], "-", "{stamp}");
    }
}
