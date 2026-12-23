//! Form helpers shared by validation and the write endpoints: field flattening,
//! October-style field flags, the writable-column whitelist and JSON-to-database
//! value binding.

use std::borrow::Cow;
use std::collections::BTreeMap;

use indexmap::IndexMap;
use laravel::db::{Value, Values};
use serde_json::{Map, Value as Json};

use crate::schema::{FieldSchema, FormSchema, Resource, is_valid_identifier};

/// Which operation a form submission belongs to.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SaveMode {
    /// `POST /admin/{resource}`.
    Create,
    /// `PUT|PATCH /admin/{resource}/{id}`.
    Update,
}

impl SaveMode {
    /// The mode name used in messages and docs.
    #[must_use]
    pub const fn as_str(self) -> &'static str {
        match self {
            Self::Create => "create",
            Self::Update => "update",
        }
    }
}

/// Widget types that render something but carry no column value.
const NON_DATA_WIDGETS: &[&str] = &["section", "partial", "hint", "html", "markup", "button"];

/// Widget types whose value is never read back into the form, so an empty
/// submitted value is the untouched widget default rather than an edit.
const NEVER_READ_WIDGETS: &[&str] = &["password", "hidden"];

/// All form fields across `fields`, `tabs` and `secondaryTabs`.
#[must_use]
pub fn flatten_fields(form: Option<&FormSchema>) -> IndexMap<String, FieldSchema> {
    let mut out = IndexMap::new();
    let Some(form) = form else {
        return out;
    };
    for (name, field) in &form.fields {
        out.insert(name.clone(), field.clone());
    }
    for tab in form.tabs.values() {
        for (name, field) in tab {
            out.insert(name.clone(), field.clone());
        }
    }
    for tab in form.secondary_tabs.values() {
        for (name, field) in tab {
            out.insert(name.clone(), field.clone());
        }
    }
    out
}

/// The form field named `name`, for the field-level upload checks: the main
/// form first, then the per-page form overrides (`create`, `update`,
/// `preview`) that the resource keeps in [`Resource::extra`] - the Go
/// adapter's `findUploadField`.
///
/// Nested paths (repeater rows, pivot fields) are not fields of a form layout
/// and do not resolve.
#[must_use]
pub fn find_upload_field(resource: &Resource, name: &str) -> Option<FieldSchema> {
    if let Some(field) = flatten_fields(resource.form.as_ref()).get(name) {
        return Some(field.clone());
    }
    for page in ["create", "update", "preview"] {
        let form = resource
            .extra
            .get(page)
            .and_then(|page| page.get("form"))
            .and_then(|form| serde_json::from_value::<FormSchema>(form.clone()).ok());
        if let Some(field) = flatten_fields(form.as_ref()).get(name) {
            return Some(field.clone());
        }
    }
    None
}

/// A boolean field flag from the schema (`readonly`, `disabled`, `hidden`,
/// `required`, `hiddenOnCreate`, ...). `true`/`1`/`"true"`/`"1"` all count.
#[must_use]
pub fn field_flag(field: &FieldSchema, name: &str) -> bool {
    flag(&field.extra, name)
}

fn flag(extra: &BTreeMap<String, Json>, name: &str) -> bool {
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

/// Read-only in either spelling: canonical `readonly` or October's `readOnly`.
#[must_use]
pub fn is_readonly(field: &FieldSchema) -> bool {
    field_flag(field, "readonly") || field_flag(field, "readOnly")
}

/// Whether the field is disabled.
#[must_use]
pub fn is_disabled(field: &FieldSchema) -> bool {
    field_flag(field, "disabled")
}

/// Whether the field is hidden from the form.
#[must_use]
pub fn is_hidden(field: &FieldSchema) -> bool {
    field_flag(field, "hidden")
}

/// Whether the field carries submittable data at all: not read-only, not
/// disabled, and not one of the display-only widgets.
#[must_use]
pub fn is_data_field(field: &FieldSchema) -> bool {
    !is_readonly(field)
        && !is_disabled(field)
        && !NON_DATA_WIDGETS.contains(&field.field_type.as_str())
}

/// Whether the field renders, validates and saves in `mode` (October's
/// `hiddenOnCreate`/`hiddenOnUpdate`/`createOnly`/`updateOnly`).
#[must_use]
pub fn visible_in(field: &FieldSchema, mode: SaveMode) -> bool {
    match mode {
        SaveMode::Create => {
            !field_flag(field, "hiddenOnCreate") && !field_flag(field, "updateOnly")
        }
        SaveMode::Update => {
            !field_flag(field, "hiddenOnUpdate") && !field_flag(field, "createOnly")
        }
    }
}

/// The nested field definitions of a `nestedform` or `repeater` field: the
/// `form:` map inside the field's pass-through keys.
#[must_use]
pub fn nested_fields(field: &FieldSchema) -> IndexMap<String, FieldSchema> {
    field
        .extra
        .get("form")
        .and_then(|form| serde_json::from_value(form.clone()).ok())
        .unwrap_or_default()
}

/// A repeater's `minItems`/`maxItems` limit, when the schema sets one.
#[must_use]
pub fn item_limit(field: &FieldSchema, name: &str) -> Option<usize> {
    field
        .extra
        .get(name)
        .and_then(Json::as_u64)
        .and_then(|limit| usize::try_from(limit).ok())
}

/// Schema defaults of read-only fields for a create.
///
/// October persists read-only fields, but this adapter never accepts them from
/// HTTP: their value is server-owned, so the schema `default` is applied on
/// create. Disabled/hidden fields and non-data widgets are left out.
#[must_use]
pub fn readonly_defaults(resource: &Resource) -> BTreeMap<String, Json> {
    let mut out = BTreeMap::new();
    for (name, field) in flatten_fields(resource.form.as_ref()) {
        if !is_readonly(&field)
            || is_disabled(&field)
            || is_hidden(&field)
            || field.extra.contains_key("relationManager")
            || NON_DATA_WIDGETS.contains(&field.field_type.as_str())
            || !visible_in(&field, SaveMode::Create)
        {
            continue;
        }
        if let Some(default) = &field.default {
            out.insert(name, default.clone());
        }
    }
    out
}

/// The rules a field validates with: its `rules` string plus `required` when
/// the schema sets `required: true` and the string does not already have it.
#[must_use]
pub fn effective_rules(field: &FieldSchema) -> String {
    let rules = field.rules.clone().unwrap_or_default();
    if !field_flag(field, "required") || has_rule(&rules, "required") {
        return rules;
    }
    if rules.is_empty() {
        "required".to_owned()
    } else {
        format!("required|{rules}")
    }
}

fn has_rule(rules: &str, name: &str) -> bool {
    rules.split('|').any(|token| {
        let token = token.trim();
        let rule = token.split(':').next().unwrap_or(token);
        rule.trim().eq_ignore_ascii_case(name)
    })
}

/// The table column a form field is stored in, or `None` when it has none:
/// invalid identifiers (dotted relation paths), display-only widgets, and
/// relations that are not a single foreign key named `<relation>_id`.
#[must_use]
pub fn field_column<'a>(name: &'a str, field: &FieldSchema) -> Option<&'a str> {
    if !is_valid_identifier(name) {
        return None;
    }
    if NON_DATA_WIDGETS.contains(&field.field_type.as_str()) {
        return None;
    }
    if field.field_type == "relation" {
        let multiple = field_flag(field, "multiple");
        return (!multiple && name.ends_with("_id")).then_some(name);
    }
    Some(name)
}

/// Whether the form can be prefilled with the field's stored value: it needs a
/// column, and secret/hidden widgets are never read back.
#[must_use]
pub fn is_readable_field(name: &str, field: &FieldSchema) -> bool {
    field_column(name, field).is_some()
        && !NEVER_READ_WIDGETS.contains(&field.field_type.as_str())
        && !is_hidden(field)
}

/// Whether a submitted value is a deliberate write.
///
/// A non-empty value always is. An empty one (`""`/`null`) of a field the form
/// cannot read back is the untouched widget default: writing it would erase a
/// stored secret or foreign key that edit pages deliberately never send. A
/// relation's `null` explicitly clears the foreign key; its `""` is "nothing
/// selected" and is skipped.
#[must_use]
pub fn is_writable_value(name: &str, field: &FieldSchema, value: &Json) -> bool {
    let empty = value.is_null() || value.as_str() == Some("");
    if !empty {
        return true;
    }
    if !is_readable_field(name, field) {
        return false;
    }
    if field.field_type == "relation" {
        return value.is_null();
    }
    true
}

/// The submitted values the adapter may persist, keyed by column.
///
/// Only form fields that map to a column and are visible in `mode` survive,
/// never `id` or October's `_`-prefixed purge keys, and empty defaults of
/// never-read widgets are dropped (see [`is_writable_value`]). A field hidden
/// in the mode (`updateOnly` on create, `createOnly` on update, ...) is not
/// written even when the client submits it.
#[must_use]
pub fn writable_values(
    resource: &Resource,
    data: &Map<String, Json>,
    mode: SaveMode,
) -> BTreeMap<String, Json> {
    let fields = flatten_fields(resource.form.as_ref());
    let mut out = BTreeMap::new();
    for (name, value) in data {
        if name.starts_with('_') || name == "id" || !is_valid_identifier(name) {
            continue;
        }
        let Some(field) = fields.get(name) else {
            continue;
        };
        // Relation-manager fields are saved by relation::save_relation, never
        // as a column (the Go adapter's splitRelationData).
        if field.extra.contains_key("relationManager") {
            continue;
        }
        if field_column(name, field).is_none() || !is_data_field(field) || !visible_in(field, mode)
        {
            continue;
        }
        if !is_writable_value(name, field, value) {
            continue;
        }
        out.insert(name.clone(), value.clone());
    }
    out
}

/// A stored record as the form page may prefill it: columns of never-read
/// fields (password/hidden widgets, see [`is_readable_field`]) are removed so
/// secrets never reach the UI. Columns without a form field are kept.
#[must_use]
pub fn readable_record(resource: &Resource, record: Json) -> Json {
    let fields = flatten_fields(resource.form.as_ref());
    let Json::Object(mut map) = record else {
        return record;
    };
    map.retain(|name, _| {
        fields
            .get(name)
            .is_none_or(|field| is_readable_field(name, field))
    });
    Json::Object(map)
}

/// Bind one JSON value as a SQL parameter.
///
/// Arrays and objects (repeater/nested-form values) are bound as JSON, which
/// every driver stores in its JSON/text column.
#[must_use]
pub fn bind_value(value: &Json) -> Value<'static> {
    match value {
        Json::Null => Value::Boolean(None),
        Json::Bool(flag) => Value::Boolean(Some(*flag)),
        Json::Number(number) => {
            if let Some(int) = number.as_i64() {
                Value::BigInteger(Some(int))
            } else if let Some(uint) = number.as_u64() {
                Value::UnsignedInteger(Some(uint))
            } else {
                Value::Double(number.as_f64())
            }
        }
        Json::String(text) => Value::Text(Some(Cow::Owned(text.clone()))),
        Json::Array(_) | Json::Object(_) => Value::json(value),
    }
}

/// Turn whitelisted values into the query builder's write set.
#[must_use]
pub fn to_db_values(values: &BTreeMap<String, Json>) -> Values {
    let mut out = Values::new();
    for (column, value) in values {
        out = out.set(column.clone(), bind_value(value));
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::schema::Resource;

    fn resource() -> Resource {
        serde_yaml_ng::from_str(
            r#"
resource: posts
table: posts
label: Posts
form:
  fields:
    title: { type: text, rules: "max:20", required: true }
    body: { type: textarea }
    slug: { type: text, readonly: true }
    owner: { type: relation, multiple: true }
    owner_id: { type: relation }
    password: { type: password }
    meta: { type: repeater }
    ignored: { type: section }
  tabs:
    Seo:
      meta_title: { type: text }
"#,
        )
        .unwrap()
    }

    #[test]
    fn flattens_fields_tabs_and_secondary_tabs() {
        let fields = flatten_fields(resource().form.as_ref());
        for name in [
            "title",
            "body",
            "slug",
            "owner",
            "password",
            "meta",
            "ignored",
            "meta_title",
        ] {
            assert!(fields.contains_key(name), "{name}");
        }
        assert_eq!(fields["title"].rules.as_deref(), Some("max:20"));
    }

    #[test]
    fn flags_and_mode_visibility_follow_october_spellings() {
        let field: FieldSchema = serde_yaml_ng::from_str(
            "type: text\nreadOnly: true\nhiddenOnCreate: true\nrequired: true\n",
        )
        .unwrap();
        assert!(is_readonly(&field));
        assert!(!is_data_field(&field));
        assert!(!visible_in(&field, SaveMode::Create));
        assert!(visible_in(&field, SaveMode::Update));
        assert_eq!(effective_rules(&field), "required");

        let field: FieldSchema =
            serde_yaml_ng::from_str("type: text\nrules: required|max:5\nrequired: true").unwrap();
        assert_eq!(effective_rules(&field), "required|max:5");
    }

    #[test]
    fn columns_and_readability() {
        let fields = flatten_fields(resource().form.as_ref());
        assert_eq!(field_column("title", &fields["title"]), Some("title"));
        assert_eq!(
            field_column("owner", &fields["owner"]),
            None,
            "multiple relation"
        );
        assert_eq!(
            field_column("owner_id", &fields["owner_id"]),
            Some("owner_id")
        );
        assert_eq!(field_column("ignored", &fields["ignored"]), None);
        assert!(!is_readable_field("password", &fields["password"]));
        assert!(
            is_readable_field("slug", &fields["slug"]),
            "readonly only blocks writing, not reading"
        );
    }

    #[test]
    fn writable_values_whitelist_and_drop_untouched_secrets() {
        let resource = resource();
        let data = serde_json::json!({
            "title": "Hello",
            "body": "",
            "slug": "hacker",
            "password": "",
            "meta": [{ "k": 1 }],
            "ignored": "x",
            "unknown": "x",
            "_token": "x",
            "id": 5,
        });
        let data = data.as_object().unwrap().clone();
        let values = writable_values(&resource, &data, SaveMode::Create);
        assert_eq!(values["title"], "Hello");
        assert_eq!(values["body"], "", "a readable field keeps its empty value");
        assert_eq!(values["meta"], serde_json::json!([{ "k": 1 }]));
        assert!(!values.contains_key("slug"), "readonly is never written");
        assert!(
            !values.contains_key("password"),
            "an untouched secret is not erased"
        );
        assert!(!values.contains_key("ignored"));
        assert!(!values.contains_key("unknown"));
        assert!(!values.contains_key("_token"));
        assert!(!values.contains_key("id"));

        let data = serde_json::json!({ "password": "new" })
            .as_object()
            .unwrap()
            .clone();
        assert_eq!(
            writable_values(&resource, &data, SaveMode::Create)["password"],
            "new"
        );
    }

    #[test]
    fn writable_values_follow_the_save_mode() {
        let resource: Resource = serde_yaml_ng::from_str(
            r#"
resource: posts
table: posts
label: Posts
form:
  fields:
    title: { type: text }
    only_create: { type: text, createOnly: true }
    only_update: { type: text, updateOnly: true }
    not_on_create: { type: text, hiddenOnCreate: true }
    not_on_update: { type: text, hiddenOnUpdate: true }
"#,
        )
        .unwrap();
        let data = serde_json::json!({
            "title": "t",
            "only_create": "c",
            "only_update": "u",
            "not_on_create": "n",
            "not_on_update": "m",
        });
        let data = data.as_object().unwrap().clone();

        let create = writable_values(&resource, &data, SaveMode::Create);
        assert_eq!(create["title"], "t");
        assert_eq!(create["only_create"], "c");
        assert!(!create.contains_key("only_update"));
        assert!(!create.contains_key("not_on_create"));
        assert_eq!(create["not_on_update"], "m");

        let update = writable_values(&resource, &data, SaveMode::Update);
        assert_eq!(update["only_update"], "u");
        assert!(!update.contains_key("only_create"));
        assert_eq!(update["not_on_create"], "n");
        assert!(!update.contains_key("not_on_update"));
    }

    #[test]
    fn readable_record_drops_never_read_columns() {
        let resource: Resource = serde_yaml_ng::from_str(
            r#"
resource: users
table: users
label: Users
form:
  fields:
    name: { type: text }
    password: { type: password }
    secret_note: { type: text, hidden: true }
"#,
        )
        .unwrap();
        let record = serde_json::json!({
            "id": 1,
            "name": "Ada",
            "password": "hash",
            "secret_note": "internal",
            "undeclared": "kept",
        });
        let record = readable_record(&resource, record);
        assert_eq!(record["name"], "Ada");
        assert_eq!(record["undeclared"], "kept", "columns without a field stay");
        assert!(record.get("password").is_none());
        assert!(record.get("secret_note").is_none());
    }

    #[test]
    fn binds_scalars_and_json() {
        assert_eq!(bind_value(&Json::from(7)), Value::BigInteger(Some(7)));
        assert_eq!(bind_value(&Json::from(true)), Value::Boolean(Some(true)));
        assert_eq!(bind_value(&Json::Null), Value::Boolean(None));
        assert_eq!(
            bind_value(&Json::from("hi")),
            Value::Text(Some(Cow::Owned("hi".to_owned())))
        );
        assert!(matches!(
            bind_value(&serde_json::json!([1, 2])),
            Value::Json(Some(_))
        ));
    }

    #[test]
    fn finds_upload_fields_in_the_main_form_and_page_overrides() {
        let resource: Resource = serde_yaml_ng::from_str(
            r#"
resource: posts
table: posts
label: Posts
form:
  fields:
    cover: { type: fileupload, accept: "image/*", maxSize: 512 }
  tabs:
    Files:
      manual: { type: fileupload }
create:
  form:
    fields:
      extra: { type: fileupload, accept: ".pdf" }
"#,
        )
        .unwrap();

        assert_eq!(
            find_upload_field(&resource, "cover")
                .unwrap()
                .accept
                .as_deref(),
            Some("image/*")
        );
        assert_eq!(
            find_upload_field(&resource, "cover").unwrap().max_size,
            Some(512)
        );
        assert!(
            find_upload_field(&resource, "manual").is_some(),
            "tab field"
        );
        assert_eq!(
            find_upload_field(&resource, "extra")
                .unwrap()
                .accept
                .as_deref(),
            Some(".pdf"),
            "per-page form override"
        );
        assert!(find_upload_field(&resource, "missing").is_none());
    }

    #[test]
    fn reads_nested_field_definitions_and_item_limits() {
        let field: FieldSchema = serde_yaml_ng::from_str(
            r#"
type: repeater
minItems: 1
maxItems: 3
form:
  qty: { type: number, rules: "required" }
  note: { type: text }
"#,
        )
        .unwrap();
        let nested = nested_fields(&field);
        assert_eq!(nested.len(), 2);
        assert_eq!(nested["qty"].field_type, "number");
        assert_eq!(nested["qty"].rules.as_deref(), Some("required"));
        assert_eq!(item_limit(&field, "minItems"), Some(1));
        assert_eq!(item_limit(&field, "maxItems"), Some(3));
        assert_eq!(item_limit(&field, "missing"), None);

        let plain: FieldSchema = serde_yaml_ng::from_str("type: text").unwrap();
        assert!(nested_fields(&plain).is_empty());
    }

    #[test]
    fn readonly_defaults_only_cover_visible_server_owned_fields() {
        let resource: Resource = serde_yaml_ng::from_str(
            r#"
resource: posts
table: posts
label: Posts
form:
  fields:
    slug: { type: text, readonly: true, default: from-schema }
    owner_id: { type: relation, readonly: true, default: 1 }
    title: { type: text, default: http }
    off: { type: text, readonly: true, default: x, disabled: true }
    gone: { type: text, readonly: true, default: x, hidden: true }
    later: { type: text, readonly: true, default: x, updateOnly: true }
    section: { type: section, readonly: true, default: x }
"#,
        )
        .unwrap();
        let defaults = readonly_defaults(&resource);
        assert_eq!(defaults["slug"], "from-schema");
        assert_eq!(defaults["owner_id"], 1);
        for skipped in ["title", "off", "gone", "later", "section"] {
            assert!(!defaults.contains_key(skipped), "{skipped}");
        }
    }
}
