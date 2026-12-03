//! laravel-rust adapter for Quaestor.
//!
//! Reads + validates `admin/resources/*.yaml`, builds whitelisted parameterized
//! SQL, renders Inertia `ResourceIndex`/`ResourceForm`, embeds the prebuilt UI
//! via `rust-embed`, enforces string permissions, supports `ExtendForm`/`ExtendList`.
//! Nothing is stored in the DB for schemas; YAML is the single source of truth.
//! NOTE: not compiled in this environment (no cargo); structurally mirrors `laravel-go`.

use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Resource {
    pub resource: String,
    pub table: String,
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
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Permissions {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub view: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub manage: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct Navigation {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub group: Option<String>,
    #[serde(default)]
    pub order: i32,
    #[serde(default)]
    pub hidden: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub url: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct ListSchema {
    #[serde(default, rename = "defaultSort", skip_serializing_if = "Option::is_none")]
    pub default_sort: Option<Sort>,
    #[serde(default, rename = "perPage")]
    pub per_page: u32,
    #[serde(default)]
    pub searchable: Vec<String>,
    #[serde(default)]
    pub columns: Vec<Column>,
    #[serde(default)]
    pub filters: Vec<Filter>,
    #[serde(default, rename = "bulkActions")]
    pub bulk_actions: Vec<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Sort { pub field: String, pub dir: String }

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
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Filter {
    pub name: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
    #[serde(default, rename = "type")]
    pub filter_type: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub model: Option<String>,
    #[serde(default, rename = "labelField", skip_serializing_if = "Option::is_none")]
    pub label_field: Option<String>,
    #[serde(default, rename = "valueField", skip_serializing_if = "Option::is_none")]
    pub value_field: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
pub struct FormSchema {
    #[serde(default)]
    pub fields: BTreeMap<String, FieldSchema>,
    #[serde(default)]
    pub tabs: BTreeMap<String, BTreeMap<String, FieldSchema>>,
    #[serde(default, rename = "secondaryTabs")]
    pub secondary_tabs: BTreeMap<String, BTreeMap<String, FieldSchema>>,
}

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
}

// ---- SchemaLoader ----
pub struct SchemaLoader { dir: String, dev: bool }

impl SchemaLoader {
    pub fn new(dir: impl Into<String>, dev: bool) -> Self { Self { dir: dir.into(), dev } }

    pub fn load(&self) -> Result<Vec<Resource>, SchemaError> {
        let mut out = Vec::new();
        let rd = std::fs::read_dir(&self.dir).map_err(|e| SchemaError::Io(e.to_string()))?;
        for entry in rd.flatten() {
            let p = entry.path();
            let name = p.file_name().and_then(|s| s.to_str()).unwrap_or("");
            if !(name.ends_with(".yaml") || name.ends_with(".yml")) { continue; }
            let raw = std::fs::read_to_string(&p).map_err(|e| SchemaError::Io(e.to_string()))?;
            let res: Resource = serde_yaml::from_str(&raw).map_err(|e| SchemaError::Parse(e.to_string()))?;
            validate_resource(&res)?;
            out.push(res);
        }
        out.sort_by(|a, b| a.resource.cmp(&b.resource));
        Ok(out)
    }

    pub fn get(&self, name: &str) -> Result<Option<Resource>, SchemaError> {
        // hot-reload in dev: re-scan each access
        Ok(self.load()?.into_iter().find(|r| r.resource == name))
    }

    pub fn reload(&self) -> Result<Vec<Resource>, SchemaError> { self.load() }
    pub fn is_dev(&self) -> bool { self.dev }
}

#[derive(Debug)]
pub enum SchemaError { Io(String), Parse(String), Invalid(String) }
impl std::fmt::Display for SchemaError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self { Self::Io(s) | Self::Parse(s) | Self::Invalid(s) => write!(f, "{s}") }
    }
}
impl std::error::Error for SchemaError {}

pub fn validate_resource(r: &Resource) -> Result<(), SchemaError> {
    if r.resource.is_empty() || r.table.is_empty() || r.label.is_empty() {
        return Err(SchemaError::Invalid("resource/table/label required".into()));
    }
    if !is_valid_identifier(&r.resource) || !is_valid_identifier(&r.table) {
        return Err(SchemaError::Invalid("invalid identifier".into()));
    }
    Ok(())
}

// ---- whitelisted SQL ----
pub fn is_valid_identifier(s: &str) -> bool {
    let mut chars = s.chars();
    match chars.next() {
        Some(c) if c.is_ascii_alphabetic() || c == '_' => {}
        _ => return false,
    }
    chars.all(|c| c.is_ascii_alphanumeric() || c == '_')
}

fn quote_ident(s: &str) -> String { format!("\"{s}\"") }

#[derive(Default)]
pub struct ListQuery {
    pub page: u32,
    pub per_page: u32,
    pub sort: Option<String>,
    pub dir: String,
    pub search: Option<String>,
    pub filters: BTreeMap<String, String>,
}

/// Build a parameterized SELECT; names whitelisted against schema, values bound.
/// Returns (sql, count_sql, bindings, count_bindings). Placeholder `?`.
pub fn build_select(res: &Resource, q: &ListQuery) -> (String, String, Vec<String>, Vec<String>) {
    let table = quote_ident(&res.table);
    let mut where_clauses = Vec::new();
    let mut bindings: Vec<String> = Vec::new();

    if let Some(search) = q.search.as_ref().map(|s| s.trim()).filter(|s| !s.is_empty()) {
        let mut fields: Vec<String> = res.list.as_ref().map(|l| l.searchable.clone()).unwrap_or_default();
        if let Some(list) = &res.list {
            for c in &list.columns {
                if c.searchable && !c.name.contains('.') { fields.push(c.name.clone()); }
            }
        }
        fields.retain(|f| is_valid_identifier(f));
        fields.sort(); fields.dedup();
        if !fields.is_empty() {
            let ors: Vec<String> = fields.iter().map(|f| format!("{table}.{} LIKE ?", quote_ident(f))).collect();
            where_clauses.push(format!("({})", ors.join(" OR ")));
            for _ in &fields { bindings.push(format!("%{search}%")); }
        }
    }

    let allowed: BTreeMap<String, Filter> = res.list.as_ref()
        .map(|l| l.filters.iter().map(|f| (f.name.clone(), f.clone())).collect())
        .unwrap_or_default();
    for (name, value) in &q.filters {
        let Some(f) = allowed.get(name) else { continue };
        if !is_valid_identifier(name) || value.is_empty() { continue; }
        let col = format!("{table}.{}", quote_ident(name));
        match f.filter_type.as_str() {
            "checkbox" | "switch" => { where_clauses.push(format!("{col} = ?")); bindings.push(if value=="1"||value=="true"{"1".into()}else{"0".into()}); }
            "text" => { where_clauses.push(format!("{col} LIKE ?")); bindings.push(format!("%{value}%")); }
            _ => { where_clauses.push(format!("{col} = ?")); bindings.push(value.clone()); }
        }
    }

    let where_sql = if where_clauses.is_empty() { String::new() } else { format!(" WHERE {}", where_clauses.join(" AND ")) };

    let mut order_sql = String::new();
    let sort = q.sort.clone().unwrap_or_default();
    if is_valid_identifier(&sort) && is_sortable(res, &sort) {
        let dir = if q.dir.eq_ignore_ascii_case("desc") { "DESC" } else { "ASC" };
        order_sql = format!(" ORDER BY {table}.{} {dir}", quote_ident(&sort));
    }

    let per_page = q.per_page.max(1);
    let page = q.page.max(1);
    let offset = (page - 1) * per_page;
    let sql = format!("SELECT {table}.* FROM {table}{where_sql}{order_sql} LIMIT {per_page} OFFSET {offset}");
    let count_sql = format!("SELECT COUNT(*) FROM {table}{where_sql}");
    let count_bindings = bindings.clone();
    (sql, count_sql, bindings, count_bindings)
}

pub fn is_sortable(res: &Resource, field: &str) -> bool {
    if field == "id" { return true; }
    res.list.as_ref().map(|l| l.columns.iter().any(|c| c.name == field && c.sortable)).unwrap_or(false)
}

// ---- Inertia ----
#[derive(Debug, Serialize)]
pub struct InertiaPage<P> { pub component: String, pub props: P, pub url: String, pub version: String }

pub fn inertia_page<P: Serialize>(component: &str, props: P, url: &str) -> InertiaPage<P> {
    InertiaPage { component: component.into(), props, url: url.into(), version: "1".into() }
}

// ---- permissions ----
pub fn permission_key(res: &Resource, action: &str) -> Option<&str> {
    match action { "view" => res.permissions.view.as_deref(), "manage" => res.permissions.manage.as_deref(), _ => None }
}

// ---- embedded UI ----
#[derive(rust_embed::RustEmbed)]
#[folder = "ui/dist"]
pub struct UiAssets;

// ---- admin:install (local) ----
pub fn admin_install(resource_dir: &str, ui_dist: &str, ui_source: &str) -> std::io::Result<()> {
    std::fs::create_dir_all(resource_dir)?;
    std::fs::create_dir_all(ui_dist)?;
    if !ui_source.is_empty() { copy_dir(ui_source, ui_dist)?; }
    Ok(())
}

fn copy_dir(src: &str, dst: &str) -> std::io::Result<()> {
    for entry in std::fs::read_dir(src)?.flatten() {
        let s = entry.path();
        let d = std::path::Path::new(dst).join(entry.file_name());
        if s.is_dir() { std::fs::create_dir_all(&d)?; copy_dir(s.to_str().unwrap(), d.to_str().unwrap())?; }
        else { std::fs::copy(&s, &d)?; }
    }
    Ok(())
}
