//! Resource schema types and the YAML [`SchemaLoader`].
//!
//! A resource schema is one YAML file under the admin resource directory
//! (`admin/resources/*.yaml`), validated and parsed into [`Resource`]. YAML is
//! the single source of truth: nothing about schemas is stored in the database.

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};
use std::sync::{Arc, PoisonError, RwLock};

use indexmap::IndexMap;
use serde::{Deserialize, Serialize};

/// One admin resource, parsed from a YAML file.
///
/// Unknown keys (October CMS aliases, per-page overrides, custom messages...)
/// are preserved in [`Resource::extra`] and serialized back to the Inertia
/// props untouched, so the UI sees the whole schema.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Resource {
    /// Unique resource key, used as the URL segment (`/admin/{resource}`).
    pub resource: String,
    /// Database table the resource lists.
    pub table: String,
    /// Human label shown in navigation and page titles.
    pub label: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub icon: Option<String>,
    #[serde(default)]
    pub permissions: Permissions,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub list: Option<ListSchema>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub form: Option<FormSchema>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub navigation: Option<Navigation>,
    /// Everything else in the YAML file, passed through to the UI.
    #[serde(flatten)]
    pub extra: BTreeMap<String, serde_json::Value>,
}

/// String permission keys declared by a resource.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Permissions {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub view: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub manage: Option<String>,
    #[serde(default, rename = "modelView", skip_serializing_if = "Option::is_none")]
    pub model_view: Option<String>,
    #[serde(
        default,
        rename = "modelCreate",
        skip_serializing_if = "Option::is_none"
    )]
    pub model_create: Option<String>,
    #[serde(
        default,
        rename = "modelUpdate",
        skip_serializing_if = "Option::is_none"
    )]
    pub model_update: Option<String>,
    #[serde(
        default,
        rename = "modelDelete",
        skip_serializing_if = "Option::is_none"
    )]
    pub model_delete: Option<String>,
}

impl Permissions {
    /// Treat empty keys as absent: an empty key declares no permission and the
    /// resource stays open, as the Go adapter's `can` does. Without this a
    /// YAML `view: ""` would parse as a required permission named `""` and
    /// every request would answer `403`.
    pub fn normalize(&mut self) {
        for key in [
            &mut self.view,
            &mut self.manage,
            &mut self.model_view,
            &mut self.model_create,
            &mut self.model_update,
            &mut self.model_delete,
        ] {
            if key.as_deref().is_some_and(|value| value.trim().is_empty()) {
                *key = None;
            }
        }
    }
}

/// Where the resource appears in the admin navigation.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Navigation {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    #[serde(default)]
    pub order: i32,
    #[serde(default)]
    pub hidden: bool,
    /// Route slug override; the default is `/admin/{resource}`.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
}

/// The `list:` section of a resource schema.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct ListSchema {
    #[serde(
        default,
        rename = "defaultSort",
        skip_serializing_if = "Option::is_none"
    )]
    pub default_sort: Option<Sort>,
    #[serde(default, rename = "perPage")]
    pub per_page: u32,
    /// October alias for [`per_page`](Self::per_page).
    #[serde(
        default,
        rename = "recordsPerPage",
        skip_serializing_if = "Option::is_none"
    )]
    pub records_per_page: Option<u32>,
    #[serde(
        default,
        rename = "perPageOptions",
        skip_serializing_if = "Vec::is_empty"
    )]
    pub per_page_options: Vec<u32>,
    #[serde(default)]
    pub searchable: Vec<String>,
    #[serde(default)]
    pub columns: Vec<Column>,
    #[serde(default)]
    pub filters: Vec<Filter>,
    #[serde(default, rename = "bulkActions")]
    pub bulk_actions: Vec<String>,
    /// Enable record reordering: the up/down controls and
    /// `POST {base}/{resource}/reorder`.
    #[serde(default, skip_serializing_if = "is_false")]
    pub reorder: bool,
    /// Column holding the sort value when [`reorder`](Self::reorder) is on
    /// (default `sort_order`).
    #[serde(
        default,
        rename = "reorderColumn",
        skip_serializing_if = "Option::is_none"
    )]
    pub reorder_column: Option<String>,
    /// Enable CSV import (`POST {base}/{resource}/import`).
    #[serde(default, skip_serializing_if = "is_false")]
    pub importable: bool,
    /// Enable CSV export (`GET {base}/{resource}/export`).
    #[serde(default, skip_serializing_if = "is_false")]
    pub exportable: bool,
    #[serde(flatten)]
    pub extra: BTreeMap<String, serde_json::Value>,
}

/// `skip_serializing_if` for opt-in flags: a false flag stays out of the JSON,
/// like the Go adapter's `omitempty`.
fn is_false(value: &bool) -> bool {
    !*value
}

impl ListSchema {
    /// The configured page size, accepting October's `recordsPerPage` alias.
    #[must_use]
    pub fn page_size(&self) -> Option<u32> {
        (self.per_page > 0)
            .then_some(self.per_page)
            .or(self.records_per_page.filter(|size| *size > 0))
    }

    /// The default sort, normalized to `(field, "asc" | "desc")`.
    #[must_use]
    pub fn default_sort(&self) -> Option<(String, String)> {
        let sort = self.default_sort.as_ref()?;
        let field = sort.field().to_owned();
        (!field.is_empty()).then(|| (field, sort.dir().to_owned()))
    }
}

/// The `defaultSort:` entry of a list schema.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Sort {
    #[serde(default)]
    pub field: String,
    /// October alias for [`field`](Self::field).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub column: Option<String>,
    #[serde(default)]
    pub dir: String,
    /// October alias for [`dir`](Self::dir).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub direction: Option<String>,
}

impl Sort {
    /// The sort field: canonical `field`, else October's `column`.
    #[must_use]
    pub fn field(&self) -> &str {
        if self.field.is_empty() {
            self.column.as_deref().unwrap_or("")
        } else {
            &self.field
        }
    }

    /// The sort direction: canonical `dir`, else October's `direction`, else `asc`.
    #[must_use]
    pub fn dir(&self) -> &str {
        let dir = if self.dir.is_empty() {
            self.direction.as_deref().unwrap_or("")
        } else {
            &self.dir
        };
        if dir.eq_ignore_ascii_case("desc") {
            "desc"
        } else {
            "asc"
        }
    }
}

/// One list column.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Column {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(default, rename = "type", skip_serializing_if = "Option::is_none")]
    pub col_type: Option<String>,
    #[serde(default)]
    pub sortable: bool,
    #[serde(default)]
    pub searchable: bool,
    #[serde(flatten)]
    pub extra: BTreeMap<String, serde_json::Value>,
}

/// One list filter.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Filter {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(default, rename = "type")]
    pub filter_type: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub model: Option<String>,
    #[serde(
        default,
        rename = "labelField",
        skip_serializing_if = "Option::is_none"
    )]
    pub label_field: Option<String>,
    #[serde(
        default,
        rename = "valueField",
        skip_serializing_if = "Option::is_none"
    )]
    pub value_field: Option<String>,
    /// Nested filters when `type: group`.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub filters: Vec<Filter>,
    #[serde(flatten)]
    pub extra: BTreeMap<String, serde_json::Value>,
}

/// The `form:` section of a resource schema.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct FormSchema {
    #[serde(default)]
    pub fields: IndexMap<String, FieldSchema>,
    #[serde(default)]
    pub tabs: IndexMap<String, IndexMap<String, FieldSchema>>,
    #[serde(default, rename = "secondaryTabs")]
    pub secondary_tabs: IndexMap<String, IndexMap<String, FieldSchema>>,
    #[serde(flatten)]
    pub extra: BTreeMap<String, serde_json::Value>,
}

/// One form field.
#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct FieldSchema {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(default, rename = "type")]
    pub field_type: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub span: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub rules: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub default: Option<serde_json::Value>,
    /// `accept` of a file input: comma-separated extensions (`.pdf`, `pdf`) or
    /// MIME types (`image/*`, `application/pdf`), enforced by the upload
    /// endpoint.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub accept: Option<String>,
    /// Maximum upload size in kilobytes, matching the UI check
    /// (`size / 1024 > maxSize`); the upload endpoint answers `413` above it.
    #[serde(default, rename = "maxSize", skip_serializing_if = "Option::is_none")]
    pub max_size: Option<u64>,
    #[serde(flatten)]
    pub extra: BTreeMap<String, serde_json::Value>,
}

/// An error while loading or validating resource schemas.
#[derive(Debug)]
pub enum SchemaError {
    Io(String),
    Parse(String),
    Invalid(String),
}

impl std::fmt::Display for SchemaError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            Self::Io(message) | Self::Parse(message) | Self::Invalid(message) => {
                f.write_str(message)
            }
        }
    }
}

impl std::error::Error for SchemaError {}

/// Loads `*.yaml` / `*.yml` resource schemas from a directory.
///
/// Outside dev mode the parsed resources are cached after the first load and
/// shared through an [`Arc`]; in dev mode every access re-scans the directory,
/// so edited YAML files show up without a restart (hot reload).
#[derive(Clone, Debug)]
pub struct SchemaLoader {
    dir: PathBuf,
    dev: bool,
    cache: Arc<RwLock<Option<Arc<[Resource]>>>>,
}

impl SchemaLoader {
    /// Load resources from `dir`; `dev` enables hot reload on every access.
    pub fn new(dir: impl Into<PathBuf>, dev: bool) -> Self {
        Self {
            dir: dir.into(),
            dev,
            cache: Arc::new(RwLock::new(None)),
        }
    }

    /// Build a loader from the environment: `QUAESTOR_RESOURCE_PATH`
    /// (default `admin/resources`) and `QUAESTOR_DEV` / `APP_DEBUG` for dev mode.
    #[must_use]
    pub fn from_env() -> Self {
        let dir = std::env::var("QUAESTOR_RESOURCE_PATH")
            .unwrap_or_else(|_| "admin/resources".to_owned());
        Self::new(dir, dev_mode_from_env())
    }

    /// The directory the loader scans.
    #[must_use]
    pub fn dir(&self) -> &Path {
        &self.dir
    }

    /// Whether dev mode (re-scan on every access) is on.
    #[must_use]
    pub fn is_dev(&self) -> bool {
        self.dev
    }

    /// Parse and validate every resource file, sorted by resource key.
    ///
    /// In production the result is cached; in dev mode the directory is
    /// re-scanned on each call.
    pub fn load(&self) -> Result<Arc<[Resource]>, SchemaError> {
        if !self.dev
            && let Some(cached) = self
                .cache
                .read()
                .unwrap_or_else(PoisonError::into_inner)
                .clone()
        {
            return Ok(cached);
        }

        let resources: Arc<[Resource]> = self.scan()?.into();
        *self.cache.write().unwrap_or_else(PoisonError::into_inner) = Some(Arc::clone(&resources));
        Ok(resources)
    }

    /// Look one resource up by key.
    pub fn get(&self, name: &str) -> Result<Option<Resource>, SchemaError> {
        Ok(self
            .load()?
            .iter()
            .find(|resource| resource.resource == name)
            .cloned())
    }

    /// Drop the cache and load again.
    pub fn reload(&self) -> Result<Arc<[Resource]>, SchemaError> {
        *self.cache.write().unwrap_or_else(PoisonError::into_inner) = None;
        self.load()
    }

    /// Scan the directory without touching the cache.
    pub fn scan(&self) -> Result<Vec<Resource>, SchemaError> {
        let entries = std::fs::read_dir(&self.dir)
            .map_err(|error| SchemaError::Io(format!("{}: {error}", self.dir.display())))?;

        let mut resources = Vec::new();
        for entry in entries.flatten() {
            let path = entry.path();
            let name = path
                .file_name()
                .and_then(|name| name.to_str())
                .unwrap_or("");
            if !(name.ends_with(".yaml") || name.ends_with(".yml")) {
                continue;
            }
            let raw = std::fs::read_to_string(&path)
                .map_err(|error| SchemaError::Io(format!("{}: {error}", path.display())))?;
            let mut resource: Resource = serde_yaml_ng::from_str(&raw)
                .map_err(|error| SchemaError::Parse(format!("{}: {error}", path.display())))?;
            resource.permissions.normalize();
            validate_resource(&resource).map_err(|error| match error {
                SchemaError::Invalid(message) => {
                    SchemaError::Invalid(format!("{}: {message}", path.display()))
                }
                other => other,
            })?;
            resources.push(resource);
        }

        resources.sort_by(|a, b| a.resource.cmp(&b.resource));
        for pair in resources.windows(2) {
            if pair[0].resource == pair[1].resource {
                return Err(SchemaError::Invalid(format!(
                    "duplicate resource key `{}`",
                    pair[0].resource
                )));
            }
        }

        Ok(resources)
    }
}

fn dev_mode_from_env() -> bool {
    ["QUAESTOR_DEV", "APP_DEBUG"].iter().any(|name| {
        std::env::var(name).is_ok_and(|value| {
            matches!(
                value.trim().to_ascii_lowercase().as_str(),
                "1" | "true" | "yes" | "on" | "local" | "development"
            )
        })
    })
}

/// Check that a resource names valid identifiers and that its SQL-facing
/// column, filter and search names are safe to interpolate as identifiers.
pub fn validate_resource(resource: &Resource) -> Result<(), SchemaError> {
    if resource.resource.is_empty() || resource.table.is_empty() || resource.label.is_empty() {
        return Err(SchemaError::Invalid("resource/table/label required".into()));
    }
    if !is_valid_identifier(&resource.resource) || !is_valid_identifier(&resource.table) {
        return Err(SchemaError::Invalid(format!(
            "invalid identifier: resource `{}`, table `{}`",
            resource.resource, resource.table
        )));
    }

    let Some(list) = &resource.list else {
        return Ok(());
    };
    for filter in walk_filters(&list.filters) {
        if filter.name.is_empty() {
            return Err(SchemaError::Invalid("filter name required".into()));
        }
        if !is_valid_identifier(&filter.name) {
            return Err(SchemaError::Invalid(format!(
                "filter `{}`: invalid identifier",
                filter.name
            )));
        }
    }
    for field in &list.searchable {
        if !is_valid_identifier(field) {
            return Err(SchemaError::Invalid(format!(
                "searchable field `{field}`: invalid identifier"
            )));
        }
    }
    if let Some((field, _)) = list.default_sort()
        && !field.is_empty()
        && !is_valid_identifier(&field)
    {
        return Err(SchemaError::Invalid(format!(
            "defaultSort field `{field}`: invalid identifier"
        )));
    }
    if let Some(column) = &list.reorder_column
        && !column.is_empty()
        && !is_valid_identifier(column)
    {
        return Err(SchemaError::Invalid(format!(
            "reorderColumn `{column}`: invalid identifier"
        )));
    }
    Ok(())
}

/// Every non-group filter, including filters nested in groups.
#[must_use]
pub fn walk_filters(filters: &[Filter]) -> Vec<&Filter> {
    fn walk<'a>(filters: &'a [Filter], out: &mut Vec<&'a Filter>) {
        for filter in filters {
            if filter.filter_type == "group" {
                walk(&filter.filters, out);
            } else {
                out.push(filter);
            }
        }
    }

    let mut out = Vec::new();
    walk(filters, &mut out);
    out
}

/// Whether `value` is a plain SQL identifier: ASCII letter or `_` first, then
/// ASCII alphanumerics or `_`. Dotted relation names are deliberately rejected.
#[must_use]
pub fn is_valid_identifier(value: &str) -> bool {
    let mut chars = value.chars();
    match chars.next() {
        Some(first) if first.is_ascii_alphabetic() || first == '_' => {}
        _ => return false,
    }
    chars.all(|c| c.is_ascii_alphanumeric() || c == '_')
}

#[cfg(test)]
mod tests {
    use super::*;

    fn dir(name: &str) -> PathBuf {
        let path = std::env::temp_dir().join(format!(
            "quaestor-rust-schema-{name}-{}",
            std::process::id()
        ));
        let _ = std::fs::remove_dir_all(&path);
        std::fs::create_dir_all(&path).expect("temp dir");
        path
    }

    const TODOS: &str = r#"
resource: todos
table: todos
label: Todos
permissions:
  view: todos.view
  manage: todos.manage
navigation:
  group: Content
  order: 10
list:
  perPage: 25
  defaultSort:
    field: title
    dir: desc
  searchable: [title]
  columns:
    - name: id
      sortable: true
    - name: title
      searchable: true
  filters:
    - name: is_done
      type: checkbox
form:
  fields:
    title:
      label: Title
      type: text
      rules: required|max:255
"#;

    #[test]
    fn parses_and_validates_a_resource() {
        let parsed: Resource = serde_yaml_ng::from_str(TODOS).expect("valid yaml");
        validate_resource(&parsed).expect("valid resource");

        assert_eq!(parsed.resource, "todos");
        assert_eq!(parsed.permissions.manage.as_deref(), Some("todos.manage"));
        assert_eq!(
            parsed.navigation.as_ref().unwrap().group.as_deref(),
            Some("Content")
        );
        assert_eq!(parsed.list.as_ref().unwrap().page_size(), Some(25));
        assert_eq!(
            parsed.list.as_ref().unwrap().default_sort(),
            Some(("title".to_owned(), "desc".to_owned()))
        );
        assert_eq!(
            parsed.form.as_ref().unwrap().fields["title"].field_type,
            "text"
        );
    }

    #[test]
    fn unknown_keys_round_trip_through_extra() {
        let parsed: Resource =
            serde_yaml_ng::from_str("resource: a\ntable: a\nlabel: A\nmodelClass: App\\A\n")
                .unwrap();
        assert_eq!(parsed.extra["modelClass"], "App\\A");
        let json = serde_json::to_value(&parsed).unwrap();
        assert_eq!(json["modelClass"], "App\\A");
    }

    #[test]
    fn october_aliases_are_understood() {
        let list: ListSchema = serde_yaml_ng::from_str(
            "recordsPerPage: 30\ndefaultSort:\n  column: created_at\n  direction: desc\n",
        )
        .unwrap();
        assert_eq!(list.page_size(), Some(30));
        assert_eq!(
            list.default_sort(),
            Some(("created_at".to_owned(), "desc".to_owned()))
        );
    }

    #[test]
    fn list_reorder_and_import_export_keys_are_typed_and_validated() {
        let list: ListSchema = serde_yaml_ng::from_str(
            "reorder: true\nreorderColumn: position\nimportable: true\nexportable: true\n",
        )
        .unwrap();
        assert!(list.reorder);
        assert_eq!(list.reorder_column.as_deref(), Some("position"));
        assert!(list.importable);
        assert!(list.exportable);

        // The keys round-trip to the UI props.
        let json = serde_json::to_value(&list).unwrap();
        assert_eq!(json["reorder"], true);
        assert_eq!(json["reorderColumn"], "position");
        assert_eq!(json["importable"], true);
        assert_eq!(json["exportable"], true);

        // Off flags stay out of the JSON, like the Go adapter's omitempty.
        let empty = serde_json::to_value(ListSchema::default()).unwrap();
        for key in ["reorder", "reorderColumn", "importable", "exportable"] {
            assert!(empty.get(key).is_none(), "{key}");
        }

        let mut resource = Resource {
            resource: "sheds".into(),
            table: "sheds".into(),
            label: "Sheds".into(),
            list: Some(ListSchema {
                reorder: true,
                reorder_column: Some("sort order; drop table".into()),
                ..ListSchema::default()
            }),
            ..Resource::default()
        };
        let error = validate_resource(&resource).unwrap_err();
        assert!(error.to_string().contains("reorderColumn"), "{error}");

        resource.list.as_mut().unwrap().reorder_column = Some("position".into());
        validate_resource(&resource).expect("a plain identifier is accepted");
    }

    #[test]
    fn rejects_invalid_identifiers() {
        let mut resource = Resource {
            resource: "todos".into(),
            table: "todos; drop table users".into(),
            label: "Todos".into(),
            ..Resource::default()
        };
        assert!(matches!(
            validate_resource(&resource),
            Err(SchemaError::Invalid(_))
        ));

        resource.table = "todos".into();
        resource.list = Some(ListSchema {
            filters: vec![Filter {
                name: "bad name".into(),
                ..Filter::default()
            }],
            ..ListSchema::default()
        });
        assert!(matches!(
            validate_resource(&resource),
            Err(SchemaError::Invalid(_))
        ));
    }

    #[test]
    fn loader_caches_in_production_and_reloads_in_dev() {
        let dir = dir("loader");
        let file = dir.join("todos.yaml");
        std::fs::write(&file, "resource: todos\ntable: todos\nlabel: One\n").unwrap();

        let loader = SchemaLoader::new(&dir, false);
        assert_eq!(loader.load().unwrap()[0].label, "One");
        std::fs::write(&file, "resource: todos\ntable: todos\nlabel: Two\n").unwrap();
        assert_eq!(
            loader.load().unwrap()[0].label,
            "One",
            "cached in production"
        );
        assert_eq!(loader.reload().unwrap()[0].label, "Two");

        let dev = SchemaLoader::new(&dir, true);
        assert_eq!(dev.load().unwrap()[0].label, "Two");
        std::fs::write(&file, "resource: todos\ntable: todos\nlabel: Three\n").unwrap();
        assert_eq!(dev.load().unwrap()[0].label, "Three", "hot reload in dev");
        assert_eq!(dev.get("todos").unwrap().unwrap().label, "Three");
        assert!(dev.get("missing").unwrap().is_none());
    }

    #[test]
    fn loader_treats_empty_permission_keys_as_absent() {
        let dir = dir("permissions");
        std::fs::write(
            dir.join("open.yaml"),
            "resource: open\ntable: todos\nlabel: Open\npermissions:\n  view: \"\"\n  manage: \"\"\n",
        )
        .unwrap();
        let resources = SchemaLoader::new(&dir, true).load().unwrap();
        assert_eq!(resources[0].permissions.view, None);
        assert_eq!(resources[0].permissions.manage, None);
    }

    #[test]
    fn loader_reports_parse_errors_with_the_file_name() {
        let dir = dir("bad");
        std::fs::write(dir.join("broken.yaml"), "resource: [unclosed\n").unwrap();
        let error = SchemaLoader::new(&dir, false).load().unwrap_err();
        assert!(matches!(error, SchemaError::Parse(_)));
        assert!(error.to_string().contains("broken.yaml"), "{error}");
    }

    #[test]
    fn loader_rejects_duplicate_resource_keys() {
        let dir = dir("dup");
        std::fs::write(dir.join("a.yaml"), "resource: todos\ntable: a\nlabel: A\n").unwrap();
        std::fs::write(dir.join("b.yml"), "resource: todos\ntable: b\nlabel: B\n").unwrap();
        let error = SchemaLoader::new(&dir, false).load().unwrap_err();
        assert!(
            error.to_string().contains("duplicate resource key `todos`"),
            "{error}"
        );
    }
}
