//! Dev-only Builder API: database introspection, schema diff, migration SQL
//! and resource YAML persistence - the Rust port of the Go adapter's
//! `builder.go` / `builder_routes.go`.
//!
//! The Builder is a development tool: the Go adapter registers its page and
//! API only when the environment is `local`/`development`, and gates DDL
//! execution behind a loopback client or the `builder.apply` permission. This
//! adapter has no separate environment: its dev signal is the schema loader's
//! dev flag (`QUAESTOR_DEV` / `APP_DEBUG`), so the Builder mounts only when
//! [`SchemaLoader::is_dev`](crate::SchemaLoader::is_dev) is on, and DDL is
//! allowed for a loopback client or a user granted `builder.apply`.
//!
//! The JSON shapes are the Go adapter's (and `spec/inertia-contract.ts`):
//! `TableInfo` / `DbColumnInfo` / `ForeignKeyInfo` for introspection,
//! `SchemaChange` for the diff, `{sql}` / `{sql, applied}` / `{applied, sql}`
//! for migrations, `{saved, path, yamlSourceOfTruth, crudUrl}` for a saved
//! resource and `{permissions}` for generated permission keys.

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};
use std::sync::Arc;

use laravel::db::{AssertSqlSafe, Connection, Driver};
use laravel::http::{Json, Request, Response, StatusCode};
use laravel::inertia::{self, Page};
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::Admin;
use crate::middleware::schema_error;
use crate::props::navigation;
use crate::schema::{Permissions, Resource, SchemaError, is_valid_identifier, validate_resource};

/// The permission key that allows Builder DDL operations from a client that
/// is not on the loopback interface, as in the Go adapter.
pub const BUILDER_PERMISSION: &str = "builder.apply";

/// One database column, mirroring the Go adapter's `DbColumnInfo` (and
/// `spec/inertia-contract.ts`).
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct DbColumnInfo {
    pub name: String,
    /// Raw database type, such as `varchar(255)`.
    #[serde(rename = "dbType")]
    pub db_type: String,
    /// Normalized widget/column type ([`normalize_db_type`]).
    #[serde(rename = "type")]
    pub column_type: String,
    pub nullable: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub default: Option<Value>,
    #[serde(skip_serializing_if = "is_false")]
    pub primary: bool,
    #[serde(skip_serializing_if = "is_false")]
    pub auto_increment: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub length: Option<u32>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub enum_values: Vec<String>,
}

fn is_false(value: &bool) -> bool {
    !*value
}

/// One foreign key constraint, mirroring the Go adapter's `ForeignKeyInfo`.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct ForeignKeyInfo {
    pub column: String,
    pub referenced_table: String,
    pub referenced_column: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub name: Option<String>,
}

/// An introspected table, mirroring the Go adapter's `TableInfo`.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct TableInfo {
    pub name: String,
    pub columns: Vec<DbColumnInfo>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub primary_key: Vec<String>,
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub foreign_keys: Vec<ForeignKeyInfo>,
}

/// One pending schema change, mirroring the Go adapter's `SchemaChange`.
#[derive(Debug, Clone, Default, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct SchemaChange {
    /// `create_table`, `drop_table`, `add_column`, `drop_column`,
    /// `rename_column` or `alter_column`.
    #[serde(rename = "type")]
    pub change_type: String,
    pub table: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub column: Option<DbColumnInfo>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub from: Option<String>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub to: Option<String>,
}

/// A generated permission key (Navigation & Permissions tab).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct PermissionKey {
    pub key: String,
    pub label: String,
    /// `view` or `manage`.
    pub action: String,
}

/// The SQL dialect migration SQL is generated for.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
pub enum Dialect {
    /// PostgreSQL (the Go adapter's default).
    #[default]
    Postgres,
    /// MySQL / MariaDB.
    MySql,
    /// SQLite.
    Sqlite,
}

impl Dialect {
    /// Parse a request `dialect` value; empty or unknown names fall back to
    /// [`Dialect::Postgres`] like the Go adapter (anything not MySQL is
    /// PostgreSQL-flavored there).
    #[must_use]
    pub fn parse(raw: &str) -> Self {
        match raw.trim().to_ascii_lowercase().as_str() {
            "mysql" | "mariadb" => Self::MySql,
            "sqlite" | "sqlite3" => Self::Sqlite,
            _ => Self::Postgres,
        }
    }

    /// The dialect matching a database driver.
    #[must_use]
    pub const fn from_driver(driver: Driver) -> Self {
        match driver {
            Driver::MySql | Driver::MariaDb => Self::MySql,
            Driver::Sqlite => Self::Sqlite,
            Driver::Postgres => Self::Postgres,
        }
    }
}

// ---- introspection -------------------------------------------------------

/// Introspect every table of the connection, sorted by name.
///
/// SQLite is read through `pragma_table_list` / `pragma_table_xinfo`, MySQL
/// and PostgreSQL through `information_schema` - the same sources Go's
/// `SQLIntrospector` reads, via the framework's schema inspector.
pub async fn tables(connection: &Connection) -> laravel::Result<Vec<TableInfo>> {
    let mut names: Vec<String> = connection
        .schema()
        .tables()
        .await?
        .into_iter()
        .map(|table| table.name)
        .collect();
    names.sort();
    let mut out = Vec::with_capacity(names.len());
    for name in names {
        out.push(table_info(connection, &name).await?);
    }
    Ok(out)
}

/// Introspect one table: columns, primary key and foreign keys.
///
/// An invalid table name is a `400` (like the Go adapter); a table that does
/// not exist has no columns and yields an empty [`TableInfo`].
pub async fn table_info(connection: &Connection, name: &str) -> laravel::Result<TableInfo> {
    if !is_valid_identifier(name) {
        return Err(laravel::abort_with(
            400,
            format!("invalid table name \"{name}\""),
        ));
    }

    let columns = connection.schema().columns(name).await?;
    let indexes = connection.schema().indexes(name).await.unwrap_or_default();
    let foreign_keys = connection
        .schema()
        .foreign_keys(name)
        .await
        .unwrap_or_default();

    let mut primary_key: Vec<String> = Vec::new();
    for index in indexes.iter().filter(|index| index.primary) {
        for column in &index.columns {
            if !primary_key.contains(column) {
                primary_key.push(column.clone());
            }
        }
    }

    let columns = columns
        .into_iter()
        .map(|column| DbColumnInfo {
            primary: primary_key.contains(&column.name),
            auto_increment: column.auto_increment,
            length: column_length(&column.type_name),
            column_type: normalize_db_type(&column.type_name).to_owned(),
            default: column.default.map(Value::String),
            db_type: column.type_name,
            name: column.name,
            nullable: column.nullable,
            enum_values: Vec::new(),
        })
        .collect();

    let mut keys = Vec::new();
    for key in foreign_keys {
        for (column, referenced) in key.columns.iter().zip(key.foreign_columns.iter()) {
            keys.push(ForeignKeyInfo {
                column: column.clone(),
                referenced_table: key.foreign_table.clone(),
                referenced_column: referenced.clone(),
                name: key.name.clone(),
            });
        }
    }

    Ok(TableInfo {
        name: name.to_owned(),
        columns,
        primary_key,
        foreign_keys: keys,
    })
}

/// The declared maximum length of a column type (`varchar(255)` -> `255`,
/// `numeric(10,2)` -> `10`), like `character_maximum_length` in Go.
#[must_use]
pub fn column_length(type_name: &str) -> Option<u32> {
    let open = type_name.find('(')?;
    let inner = &type_name[open + 1..];
    let digits: String = inner
        .chars()
        .take_while(|c| c.is_ascii_digit() || c.is_whitespace())
        .filter(char::is_ascii_digit)
        .collect();
    (!digits.is_empty()).then(|| digits.parse().ok()).flatten()
}

/// Map a raw database type to a widget/column type, as the Go adapter's
/// `NormalizeDBType` does.
#[must_use]
pub fn normalize_db_type(db_type: &str) -> &'static str {
    let kind = db_type.to_ascii_lowercase();
    if kind.contains("int") || kind.contains("serial") {
        "number"
    } else if kind.contains("bool") {
        "switch"
    } else if kind.contains("timestamp") || kind.contains("datetime") {
        "datetime"
    } else if kind == "date" {
        "date"
    } else if kind.contains("time") {
        "time"
    } else if kind.contains("json") {
        "repeater"
    } else if kind.contains("char") || kind.contains("text") || kind.contains("uuid") {
        "text"
    } else if kind.contains("enum") {
        "select"
    } else {
        "text"
    }
}

// ---- schema diff ---------------------------------------------------------

/// Compute the changes that turn `current` into `desired`, like the Go
/// adapter's `DiffSchema`.
#[must_use]
pub fn diff_schema(current: &TableInfo, desired: &TableInfo) -> Vec<SchemaChange> {
    let mut changes = Vec::new();
    let table = if desired.name.is_empty() {
        current.name.clone()
    } else {
        desired.name.clone()
    };

    if current.name.is_empty() {
        changes.push(SchemaChange {
            change_type: "create_table".to_owned(),
            table: table.clone(),
            ..SchemaChange::default()
        });
        changes.extend(column_adds(&table, &desired.columns));
        return changes;
    }

    let current_by_name: BTreeMap<&str, &DbColumnInfo> = current
        .columns
        .iter()
        .map(|column| (column.name.as_str(), column))
        .collect();
    let desired_by_name: BTreeMap<&str, &DbColumnInfo> = desired
        .columns
        .iter()
        .map(|column| (column.name.as_str(), column))
        .collect();

    for column in &desired.columns {
        if !current_by_name.contains_key(column.name.as_str()) {
            changes.push(SchemaChange {
                change_type: "add_column".to_owned(),
                table: table.clone(),
                column: Some(column.clone()),
                ..SchemaChange::default()
            });
        }
    }
    for column in &current.columns {
        if !desired_by_name.contains_key(column.name.as_str()) {
            changes.push(SchemaChange {
                change_type: "drop_column".to_owned(),
                table: table.clone(),
                column: Some(column.clone()),
                ..SchemaChange::default()
            });
        }
    }
    for column in &desired.columns {
        if let Some(previous) = current_by_name.get(column.name.as_str())
            && column_changed(previous, column)
        {
            changes.push(SchemaChange {
                change_type: "alter_column".to_owned(),
                table: table.clone(),
                column: Some(column.clone()),
                ..SchemaChange::default()
            });
        }
    }

    changes.sort_by(|a, b| a.change_type.cmp(&b.change_type));
    changes
}

fn column_adds(table: &str, columns: &[DbColumnInfo]) -> Vec<SchemaChange> {
    columns
        .iter()
        // The synthetic PK `id` is created by CREATE TABLE; don't re-add it.
        .filter(|column| !(column.name == "id" && (column.primary || column.auto_increment)))
        .map(|column| SchemaChange {
            change_type: "add_column".to_owned(),
            table: table.to_owned(),
            column: Some(column.clone()),
            ..SchemaChange::default()
        })
        .collect()
}

fn column_changed(a: &DbColumnInfo, b: &DbColumnInfo) -> bool {
    a.db_type != b.db_type
        || a.nullable != b.nullable
        || default_text(&a.default) != default_text(&b.default)
        || a.length != b.length
}

/// The Go adapter's `toString(Default)`: the default as text, empty when nil.
fn default_text(default: &Option<Value>) -> String {
    match default {
        None | Some(Value::Null) => String::new(),
        Some(Value::String(text)) => text.clone(),
        Some(Value::Bool(flag)) => u8::from(*flag).to_string(),
        Some(Value::Number(number)) => match (number.as_i64(), number.as_u64()) {
            (Some(int), _) => int.to_string(),
            (_, Some(uint)) => uint.to_string(),
            _ => number.to_string(),
        },
        Some(value) => value.to_string(),
    }
}

// ---- migration SQL -------------------------------------------------------

/// Quote an identifier for the dialect, segment by segment (dotted names).
#[must_use]
pub fn quote_ident(dialect: Dialect, ident: &str) -> String {
    let (open, close) = if dialect == Dialect::MySql {
        ('`', '`')
    } else {
        ('"', '"')
    };
    ident
        .split('.')
        .map(|part| format!("{open}{part}{close}"))
        .collect::<Vec<_>>()
        .join(".")
}

fn quote_cols(dialect: Dialect, columns: &[String]) -> String {
    columns
        .iter()
        .map(|column| quote_ident(dialect, column))
        .collect::<Vec<_>>()
        .join(", ")
}

/// Map a column to a SQL type for the dialect, like the Go adapter's
/// `SQLType`: a raw `dbType` wins (whitelisted by [`sanitize_type`]), else the
/// normalized widget type decides.
#[must_use]
pub fn sql_type(dialect: Dialect, column: &DbColumnInfo) -> String {
    if !column.db_type.is_empty() {
        // Already a raw DB type; the whitelist truncates at a terminator.
        // A type the whitelist does not know (SQLite or PostgreSQL report
        // `character varying(64)`) falls back to the normalized mapping
        // instead of emitting an empty type.
        let sanitized = sanitize_type(&column.db_type);
        if !sanitized.is_empty() {
            return sanitized;
        }
    }
    match column.column_type.as_str() {
        "number" => "INTEGER".to_owned(),
        "switch" | "checkbox" | "boolean" => match dialect {
            Dialect::MySql => "TINYINT(1)".to_owned(),
            Dialect::Sqlite => "INTEGER".to_owned(),
            Dialect::Postgres => "BOOLEAN".to_owned(),
        },
        "datetime" | "timestamp" => match dialect {
            Dialect::MySql => "DATETIME".to_owned(),
            Dialect::Sqlite => "TEXT".to_owned(),
            Dialect::Postgres => "TIMESTAMP".to_owned(),
        },
        "date" | "time" => match dialect {
            Dialect::Sqlite => "TEXT".to_owned(),
            _ => column.column_type.to_ascii_uppercase(),
        },
        "text" | "textarea" | "email" | "password" => match column.length {
            Some(length) if length > 0 => format!("VARCHAR({length})"),
            _ => "TEXT".to_owned(),
        },
        "repeater" | "relation" => match dialect {
            Dialect::MySql => "JSON".to_owned(),
            Dialect::Sqlite => "TEXT".to_owned(),
            Dialect::Postgres => "JSONB".to_owned(),
        },
        _ => match column.length {
            Some(length) if length > 0 => format!("VARCHAR({length})"),
            _ => "VARCHAR(255)".to_owned(),
        },
    }
}

fn pk_type(dialect: Dialect) -> &'static str {
    match dialect {
        Dialect::MySql => "BIGINT AUTO_INCREMENT",
        Dialect::Sqlite => "INTEGER",
        Dialect::Postgres => "BIGSERIAL",
    }
}

/// Whitelist a raw SQL type: truncate at a statement terminator and accept
/// only `name`, `name(n)`, `name(n, m)`, with an optional `varying`,
/// `precision`, `with time zone` or `without time zone` suffix. Anything else
/// is rejected (empty).
#[must_use]
pub fn sanitize_type(raw: &str) -> String {
    let mut text = raw.trim();
    if let Some(index) = text.find(';') {
        text = text[..index].trim();
    }
    if valid_sql_type(text) {
        text.to_owned()
    } else {
        String::new()
    }
}

fn valid_sql_type(text: &str) -> bool {
    let bytes = text.as_bytes();
    let mut index = 0;
    if !bytes.first().is_some_and(u8::is_ascii_alphabetic) {
        return false;
    }
    index += 1;
    while index < bytes.len() && (bytes[index].is_ascii_alphanumeric() || bytes[index] == b'_') {
        index += 1;
    }
    let mut rest = text[index..].trim_start();
    if rest.starts_with('(') {
        let Some(close) = rest.find(')') else {
            return false;
        };
        let inner = &rest[1..close];
        let valid_inner = inner.split(',').all(|part| {
            let part = part.trim();
            !part.is_empty() && part.bytes().all(|byte| byte.is_ascii_digit())
        }) && inner.split(',').count() <= 2;
        if !valid_inner {
            return false;
        }
        rest = rest[close + 1..].trim_start();
    }
    if rest.is_empty() {
        return true;
    }
    let suffix = rest
        .split_whitespace()
        .map(str::to_ascii_lowercase)
        .collect::<Vec<_>>()
        .join(" ");
    matches!(
        suffix.as_str(),
        "varying" | "precision" | "with time zone" | "without time zone"
    )
}

fn change_rank(change_type: &str) -> u8 {
    match change_type {
        "create_table" => 0,
        "add_column" => 1,
        "rename_column" => 2,
        "alter_column" => 3,
        "drop_column" => 4,
        "drop_table" => 5,
        _ => 9,
    }
}

/// Generate migration SQL for a list of changes, like the Go adapter's
/// `GenerateMigration`: identifiers are validated and quoted, and anything
/// invalid is silently skipped rather than interpolated.
#[must_use]
pub fn generate_migration(dialect: Dialect, changes: &[SchemaChange]) -> String {
    let mut sorted: Vec<&SchemaChange> = changes.iter().collect();
    sorted.sort_by_key(|change| change_rank(&change.change_type));

    let mut statements = Vec::new();
    for change in sorted {
        if !is_valid_identifier(&change.table) {
            continue;
        }
        let table = quote_ident(dialect, &change.table);
        match change.change_type.as_str() {
            "create_table" => statements.push(format!(
                "CREATE TABLE {table} (id {} PRIMARY KEY)",
                pk_type(dialect)
            )),
            "drop_table" => statements.push(format!("DROP TABLE IF EXISTS {table}")),
            "add_column" => {
                let Some(column) = &change.column else {
                    continue;
                };
                if !is_valid_identifier(&column.name) {
                    continue;
                }
                let mut statement = format!(
                    "ALTER TABLE {table} ADD COLUMN {} {}",
                    quote_ident(dialect, &column.name),
                    sql_type(dialect, column)
                );
                if !column.nullable {
                    statement.push_str(" NOT NULL");
                }
                statements.push(statement);
            }
            "drop_column" => {
                let Some(column) = &change.column else {
                    continue;
                };
                if !is_valid_identifier(&column.name) {
                    continue;
                }
                statements.push(format!(
                    "ALTER TABLE {table} DROP COLUMN {}",
                    quote_ident(dialect, &column.name)
                ));
            }
            "rename_column" => {
                let (Some(from), Some(to)) = (&change.from, &change.to) else {
                    continue;
                };
                if !is_valid_identifier(from) || !is_valid_identifier(to) {
                    continue;
                }
                statements.push(format!(
                    "ALTER TABLE {table} RENAME COLUMN {} TO {}",
                    quote_ident(dialect, from),
                    quote_ident(dialect, to)
                ));
            }
            "alter_column" => {
                let Some(column) = &change.column else {
                    continue;
                };
                if !is_valid_identifier(&column.name) {
                    continue;
                }
                let column_name = quote_ident(dialect, &column.name);
                let column_type = sql_type(dialect, column);
                if dialect == Dialect::MySql {
                    statements.push(format!(
                        "ALTER TABLE {table} MODIFY COLUMN {column_name} {column_type}"
                    ));
                } else {
                    statements.push(format!(
                        "ALTER TABLE {table} ALTER COLUMN {column_name} TYPE {column_type}"
                    ));
                }
            }
            _ => {}
        }
    }

    if statements.is_empty() {
        String::new()
    } else {
        statements.join(";\n") + ";\n"
    }
}

/// Emit a full `CREATE TABLE` for a desired table, like the Go adapter's
/// `CreateTableSQL`: an empty string means the table (or a PK) name is
/// invalid. Invalid column/FK names are dropped.
#[must_use]
pub fn create_table_sql(dialect: Dialect, table: &TableInfo) -> String {
    if !is_valid_identifier(&table.name) {
        return String::new();
    }
    for key in &table.primary_key {
        // PK names go into raw SQL: validate like every other identifier.
        if !is_valid_identifier(key) {
            return String::new();
        }
    }

    let has_primary_key = !table.primary_key.is_empty();
    let mut columns = Vec::new();
    for column in &table.columns {
        if !is_valid_identifier(&column.name) {
            continue;
        }
        let mut definition = format!(
            "{} {}",
            quote_ident(dialect, &column.name),
            sql_type(dialect, column)
        );
        if !column.nullable {
            definition.push_str(" NOT NULL");
        }
        if column.primary && !has_primary_key {
            definition.push_str(" PRIMARY KEY");
        }
        columns.push(definition);
    }
    if has_primary_key {
        columns.push(format!(
            "PRIMARY KEY ({})",
            quote_cols(dialect, &table.primary_key)
        ));
    } else {
        columns.insert(0, format!("id {} PRIMARY KEY", pk_type(dialect)));
    }
    for key in &table.foreign_keys {
        if !is_valid_identifier(&key.column)
            || !is_valid_identifier(&key.referenced_table)
            || !is_valid_identifier(&key.referenced_column)
        {
            continue;
        }
        columns.push(format!(
            "FOREIGN KEY ({}) REFERENCES {} ({})",
            quote_ident(dialect, &key.column),
            quote_ident(dialect, &key.referenced_table),
            quote_ident(dialect, &key.referenced_column)
        ));
    }

    format!(
        "CREATE TABLE {} (\n  {}\n);",
        quote_ident(dialect, &table.name),
        columns.join(",\n  ")
    )
}

/// Execute generated SQL statement by statement on the connection, like the
/// Go adapter's `ApplyMigration`. The SQL comes from this module's generators
/// (whitelisted identifiers), never from the request verbatim.
pub async fn apply_migration(connection: &Connection, sql: &str) -> laravel::Result<()> {
    for statement in sql.split(';') {
        let statement = statement.trim();
        if statement.is_empty() {
            continue;
        }
        connection
            .query(AssertSqlSafe(statement.to_owned()))
            .statement()
            .await?;
    }
    Ok(())
}

// ---- YAML persistence ----------------------------------------------------

/// Write `admin/resources/{name}.yaml`, like the Go adapter's
/// `WriteResource`: the resource is validated first and YAML is the only
/// store (nothing goes into the database).
pub fn write_resource(dir: &Path, resource: &Resource) -> Result<PathBuf, SchemaError> {
    validate_resource(resource)?;
    std::fs::create_dir_all(dir)
        .map_err(|error| SchemaError::Io(format!("{}: {error}", dir.display())))?;
    let path = dir.join(format!(
        "{}.yaml",
        safe_resource_file_name(&resource.resource)
    ));
    let yaml = serde_yaml_ng::to_string(resource)
        .map_err(|error| SchemaError::Parse(error.to_string()))?;
    std::fs::write(&path, yaml)
        .map_err(|error| SchemaError::Io(format!("{}: {error}", path.display())))?;
    Ok(path)
}

/// The file stem of a resource: lowercased, with everything but ASCII
/// `a-z`, `0-9`, `_` and `-` replaced by `_` (path traversal included).
#[must_use]
pub fn safe_resource_file_name(name: &str) -> String {
    name.to_lowercase()
        .chars()
        .map(|c| {
            if c.is_ascii_lowercase() || c.is_ascii_digit() || c == '_' || c == '-' {
                c
            } else {
                '_'
            }
        })
        .collect()
}

/// A minimal model stub for the Resource tab (optional, like Go's
/// `GenerateModel` - in Rust, with a `.rs` file name).
#[must_use]
pub fn generate_model(resource: &Resource) -> String {
    format!(
        "// generated model stub for {} (table {})\n// schema-driven; no DB tags required\npub struct {} {{\n    pub id: i64,\n}}\n",
        resource.resource,
        resource.table,
        model_name(&resource.resource)
    )
}

fn model_name(resource: &str) -> String {
    let name = resource
        .split(['_', '-', ' '])
        .filter(|part| !part.is_empty())
        .map(|part| {
            let mut chars = part.chars();
            match chars.next() {
                Some(first) => first.to_uppercase().collect::<String>() + chars.as_str(),
                None => String::new(),
            }
        })
        .collect::<String>();
    if name.is_empty() {
        "Model".to_owned()
    } else {
        name
    }
}

/// The `view` + `manage` keys of a resource, like the Go adapter's
/// `PermissionKeys`: explicit schema keys win over `{resource}.{action}`.
#[must_use]
pub fn permission_keys(resource: &Resource) -> Vec<PermissionKey> {
    let view = resource
        .permissions
        .view
        .clone()
        .filter(|key| !key.is_empty())
        .unwrap_or_else(|| format!("{}.view", resource.resource));
    let manage = resource
        .permissions
        .manage
        .clone()
        .filter(|key| !key.is_empty())
        .unwrap_or_else(|| format!("{}.manage", resource.resource));
    vec![
        PermissionKey {
            key: view,
            label: format!("{} — просмотр", resource.label),
            action: "view".to_owned(),
        },
        PermissionKey {
            key: manage,
            label: format!("{} — управление", resource.label),
            action: "manage".to_owned(),
        },
    ]
}

// ---- HTTP handlers -------------------------------------------------------

fn json_response(value: Value) -> Response {
    Response::new(Json(value))
}

fn parse_body<T: serde::de::DeserializeOwned>(request: &Request) -> laravel::Result<T> {
    let value: Value = request.parse()?;
    serde_json::from_value(value)
        .map_err(|error| laravel::abort_with(400, format!("invalid json: {error}")))
}

fn query_params(request: &Request) -> BTreeMap<String, String> {
    serde_urlencoded::from_str(request.uri().query().unwrap_or_default()).unwrap_or_default()
}

/// The dialect of a migration request: the submitted `dialect`, else the
/// default connection's driver, else PostgreSQL (the Go adapter's default).
fn resolve_dialect(raw: &str) -> Dialect {
    if !raw.trim().is_empty() {
        return Dialect::parse(raw);
    }
    match laravel::db::default_connection() {
        Ok(connection) => Dialect::from_driver(connection.driver()),
        Err(_) => Dialect::default(),
    }
}

/// `GET /{admin}/builder`: the dev-only Builder page.
pub async fn page(admin: Arc<Admin>, request: Request) -> laravel::Result<Page> {
    if !admin.loader().is_dev() {
        return Err(laravel::abort(404));
    }
    let resources = admin
        .loader()
        .load()
        .map_err(|error| schema_error(&error))?;
    let tables = match laravel::db::default_connection() {
        Ok(connection) => tables(&connection).await.unwrap_or_default(),
        Err(_) => Vec::new(),
    };
    let tab = query_params(&request).remove("tab").unwrap_or_default();

    Ok(inertia::render(
        "Builder",
        serde_json::json!({
            "environment": "local",
            "baseUrl": admin.base_url(),
            "resources": &resources[..],
            "navigation": navigation(&resources, admin.base_url()),
            "tables": tables,
            "permissionKeys": [],
            "pendingChanges": [],
            "tab": tab,
        }),
    ))
}

/// `GET /{admin}/builder/tables`: every table, or an empty list when no
/// database is configured (like the Go adapter without an introspector).
pub async fn tables_endpoint(_admin: Arc<Admin>, _request: Request) -> laravel::Result<Response> {
    let Ok(connection) = laravel::db::default_connection() else {
        return Ok(json_response(serde_json::json!({ "tables": [] })));
    };
    let tables = tables(&connection)
        .await
        .map_err(|error| laravel::abort_with(500, error.to_string()))?;
    Ok(json_response(serde_json::json!({ "tables": tables })))
}

/// `POST /{admin}/builder/introspect` `{name}`: one table's full info.
pub async fn introspect_endpoint(
    _admin: Arc<Admin>,
    request: Request,
) -> laravel::Result<Response> {
    #[derive(Default, Deserialize)]
    #[serde(default)]
    struct Body {
        name: String,
    }
    let body: Body = parse_body(&request)?;
    let Ok(connection) = laravel::db::default_connection() else {
        return Err(laravel::abort_with(503, "no introspector"));
    };
    let table = table_info(&connection, &body.name)
        .await
        .map_err(|error| laravel::abort_with(400, error.to_string()))?;
    Ok(json_response(
        serde_json::to_value(table).unwrap_or(Value::Null),
    ))
}

/// `POST /{admin}/builder/diff` `{current, desired}`: the pending changes.
pub async fn diff_endpoint(_admin: Arc<Admin>, request: Request) -> laravel::Result<Response> {
    #[derive(Default, Deserialize)]
    #[serde(default)]
    struct Body {
        current: TableInfo,
        desired: TableInfo,
    }
    let body: Body = parse_body(&request)?;
    let changes = diff_schema(&body.current, &body.desired);
    Ok(json_response(serde_json::json!({ "changes": changes })))
}

/// `POST /{admin}/builder/migration` `{changes, dialect}`: SQL generation.
pub async fn migration_endpoint(_admin: Arc<Admin>, request: Request) -> laravel::Result<Response> {
    #[derive(Default, Deserialize)]
    #[serde(default)]
    struct Body {
        changes: Vec<SchemaChange>,
        dialect: String,
    }
    let body: Body = parse_body(&request)?;
    let dialect = resolve_dialect(&body.dialect);
    let sql = generate_migration(dialect, &body.changes);
    Ok(json_response(serde_json::json!({ "sql": sql })))
}

/// `POST /{admin}/builder/table` `{table, dialect?, apply?}`: create-table SQL,
/// executed when `apply` is set (and the DDL guard passes).
pub async fn create_table_endpoint(
    admin: Arc<Admin>,
    request: Request,
) -> laravel::Result<Response> {
    #[derive(Default, Deserialize)]
    #[serde(default)]
    struct Body {
        table: TableInfo,
        dialect: String,
        apply: bool,
    }
    let body: Body = parse_body(&request)?;
    let dialect = resolve_dialect(&body.dialect);
    let sql = create_table_sql(dialect, &body.table);
    if sql.is_empty() {
        return Err(laravel::abort_with(400, "invalid table name"));
    }
    let mut applied = false;
    if body.apply {
        apply_sql(&admin, &request, &sql).await?;
        applied = true;
    }
    Ok(json_response(
        serde_json::json!({ "sql": sql, "applied": applied }),
    ))
}

/// `POST /{admin}/builder/apply` `{changes, dialect?}`: generate and execute.
///
/// Guardrail: the endpoint accepts a schema diff, never raw SQL; the SQL is
/// generated here from whitelisted identifiers.
pub async fn apply_endpoint(admin: Arc<Admin>, request: Request) -> laravel::Result<Response> {
    #[derive(Default, Deserialize)]
    #[serde(default)]
    struct Body {
        changes: Vec<SchemaChange>,
        dialect: String,
    }
    let body: Body = parse_body(&request)?;
    let dialect = resolve_dialect(&body.dialect);
    let sql = generate_migration(dialect, &body.changes);
    if sql.trim().is_empty() {
        return Err(laravel::abort_with(400, "no changes to apply"));
    }
    apply_sql(&admin, &request, &sql).await?;
    Ok(json_response(
        serde_json::json!({ "applied": true, "sql": sql }),
    ))
}

/// `POST /{admin}/builder/resource`: validate and write the YAML, then reload
/// the schema loader so the CRUD is immediately available.
pub async fn save_resource_endpoint(
    admin: Arc<Admin>,
    request: Request,
) -> laravel::Result<Response> {
    if !admin.loader().is_dev() {
        return Err(laravel::abort(404));
    }
    let resource: Resource = parse_body(&request)?;
    let path = write_resource(admin.loader().dir(), &resource)
        .map_err(|error| laravel::abort_with(400, error.to_string()))?;
    let _ = admin.loader().reload();
    Ok(json_response(serde_json::json!({
        "saved": true,
        "path": path.display().to_string(),
        "yamlSourceOfTruth": true,
        "crudUrl": format!("{}/{}", admin.base_url(), resource.resource),
    })))
}

/// `POST /{admin}/builder/permissions`: the `view`/`manage` keys of a
/// resource being edited.
pub async fn permissions_endpoint(
    _admin: Arc<Admin>,
    request: Request,
) -> laravel::Result<Response> {
    #[derive(Default, Deserialize)]
    #[serde(default)]
    struct Body {
        resource: String,
        label: String,
        permissions: Permissions,
    }
    let body: Body = parse_body(&request)?;
    let resource = Resource {
        resource: body.resource,
        label: body.label,
        permissions: body.permissions,
        ..Resource::default()
    };
    Ok(json_response(
        serde_json::json!({ "permissions": permission_keys(&resource) }),
    ))
}

/// `POST /{admin}/builder/model`: validate the resource and return a model
/// stub plus its file name.
pub async fn model_endpoint(_admin: Arc<Admin>, request: Request) -> laravel::Result<Response> {
    let resource: Resource = parse_body(&request)?;
    validate_resource(&resource).map_err(|error| laravel::abort_with(400, error.to_string()))?;
    Ok(json_response(serde_json::json!({
        "model": generate_model(&resource),
        "filename": format!("{}.rs", safe_resource_file_name(&resource.resource)),
    })))
}

/// The DDL guard shared by apply and create-table: dev only, and loopback or
/// `builder.apply` (the Go adapter's `applySQL` / `builderDDLAllowed`).
async fn apply_sql(admin: &Admin, request: &Request, sql: &str) -> laravel::Result<()> {
    if !admin.loader().is_dev() {
        return Err(laravel::abort(404));
    }
    if !(request.ip().is_loopback() || admin.has_permission(BUILDER_PERMISSION)) {
        return Err(laravel::abort_with(
            StatusCode::FORBIDDEN,
            format!(
                "forbidden: Builder DDL requires the {BUILDER_PERMISSION} permission or a loopback address"
            ),
        ));
    }
    let Ok(connection) = laravel::db::default_connection() else {
        return Err(laravel::abort_with(
            StatusCode::SERVICE_UNAVAILABLE,
            "no SQL repository to apply migration",
        ));
    };
    apply_migration(&connection, sql)
        .await
        .map_err(|error| laravel::abort_with(500, error.to_string()))
}

#[cfg(test)]
mod tests {
    use super::*;

    fn column(name: &str, db_type: &str, nullable: bool) -> DbColumnInfo {
        DbColumnInfo {
            name: name.to_owned(),
            db_type: db_type.to_owned(),
            column_type: normalize_db_type(db_type).to_owned(),
            nullable,
            ..DbColumnInfo::default()
        }
    }

    #[test]
    fn normalize_db_type_maps_to_widget_types() {
        for (raw, want) in [
            ("integer", "number"),
            ("bigint", "number"),
            ("serial", "number"),
            ("boolean", "switch"),
            ("bool", "switch"),
            ("timestamp without time zone", "datetime"),
            ("timestamptz", "datetime"),
            ("datetime", "datetime"),
            ("date", "date"),
            ("time", "time"),
            ("jsonb", "repeater"),
            ("json", "repeater"),
            ("varchar", "text"),
            ("text", "text"),
            ("character varying", "text"),
            ("uuid", "text"),
            ("numeric", "text"),
            ("enum", "select"),
        ] {
            assert_eq!(normalize_db_type(raw), want, "{raw}");
        }
    }

    #[test]
    fn column_length_reads_the_declared_size() {
        assert_eq!(column_length("varchar(255)"), Some(255));
        assert_eq!(column_length("character varying(64)"), Some(64));
        assert_eq!(column_length("numeric(10,2)"), Some(10));
        assert_eq!(column_length("text"), None);
        assert_eq!(column_length("integer"), None);
    }

    #[test]
    fn diff_reports_added_removed_and_altered_columns() {
        let current = TableInfo {
            name: "todos".into(),
            columns: vec![
                column("id", "integer", false),
                column("serial", "varchar", false),
                column("old", "text", true),
            ],
            ..TableInfo::default()
        };
        let desired = TableInfo {
            name: "todos".into(),
            columns: vec![
                column("id", "integer", false),
                column("serial", "varchar", true),
                column("location", "text", true),
            ],
            ..TableInfo::default()
        };
        let changes = diff_schema(&current, &desired);
        assert!(
            changes
                .iter()
                .any(|change| change.change_type == "add_column"
                    && change.column.as_ref().is_some_and(|c| c.name == "location"))
        );
        assert!(
            changes
                .iter()
                .any(|change| change.change_type == "drop_column"
                    && change.column.as_ref().is_some_and(|c| c.name == "old"))
        );
        assert!(
            changes
                .iter()
                .any(|change| change.change_type == "alter_column"
                    && change.column.as_ref().is_some_and(|c| c.name == "serial"))
        );
        // Sorted by type: add_column < alter_column < drop_column.
        let types: Vec<&str> = changes
            .iter()
            .map(|change| change.change_type.as_str())
            .collect();
        let mut sorted = types.clone();
        sorted.sort_unstable();
        assert_eq!(types, sorted);
    }

    #[test]
    fn diff_of_an_empty_current_creates_the_table_and_its_columns() {
        let desired = TableInfo {
            name: "t".into(),
            columns: vec![
                DbColumnInfo {
                    primary: true,
                    auto_increment: true,
                    ..column("id", "integer", false)
                },
                column("title", "text", true),
            ],
            ..TableInfo::default()
        };
        let changes = diff_schema(&TableInfo::default(), &desired);
        assert_eq!(changes[0].change_type, "create_table");
        // The synthetic id PK is not re-added; the ordinary column is.
        assert!(
            changes[1..]
                .iter()
                .all(|change| change.column.as_ref().is_some_and(|c| c.name != "id"))
        );
        assert!(
            changes[1..]
                .iter()
                .any(|change| change.column.as_ref().is_some_and(|c| c.name == "title"))
        );
    }

    #[test]
    fn migration_sql_is_safe() {
        let length = Some(64);
        let changes = vec![
            SchemaChange {
                change_type: "add_column".into(),
                table: "todos".into(),
                column: Some(DbColumnInfo {
                    name: "serial".into(),
                    db_type: "varchar".into(),
                    nullable: false,
                    length,
                    ..DbColumnInfo::default()
                }),
                ..SchemaChange::default()
            },
            SchemaChange {
                change_type: "drop_column".into(),
                table: "todos".into(),
                column: Some(column("old", "text", true)),
                ..SchemaChange::default()
            },
            // Injection attempts: invalid identifiers are skipped.
            SchemaChange {
                change_type: "add_column".into(),
                table: "todos; drop table x".into(),
                column: Some(column("x", "text", true)),
                ..SchemaChange::default()
            },
            SchemaChange {
                change_type: "add_column".into(),
                table: "todos".into(),
                column: Some(column("x; drop table y", "text", true)),
                ..SchemaChange::default()
            },
            SchemaChange {
                change_type: "drop_table".into(),
                table: "todos; drop table y".into(),
                ..SchemaChange::default()
            },
        ];
        let sql = generate_migration(Dialect::Postgres, &changes);
        assert!(
            sql.contains("ALTER TABLE \"todos\" ADD COLUMN \"serial\" varchar NOT NULL"),
            "{sql}"
        );
        assert!(sql.contains("DROP COLUMN \"old\""), "{sql}");
        assert!(!sql.to_uppercase().contains("DROP TABLE"), "{sql}");
        assert!(!sql.contains("; drop table"), "{sql}");
        assert!(!sql.contains("\"x; drop table y\""), "{sql}");
    }

    #[test]
    fn migration_orders_statements_by_change_rank() {
        let changes = vec![
            SchemaChange {
                change_type: "drop_column".into(),
                table: "t".into(),
                column: Some(column("b", "text", true)),
                ..SchemaChange::default()
            },
            SchemaChange {
                change_type: "add_column".into(),
                table: "t".into(),
                column: Some(column("a", "text", true)),
                ..SchemaChange::default()
            },
        ];
        let sql = generate_migration(Dialect::Postgres, &changes);
        let add = sql.find("ADD COLUMN").expect("add");
        let drop = sql.find("DROP COLUMN").expect("drop");
        assert!(add < drop, "{sql}");
    }

    #[test]
    fn mysql_dialect_quotes_with_backticks() {
        let changes = vec![SchemaChange {
            change_type: "add_column".into(),
            table: "todos".into(),
            column: Some(DbColumnInfo {
                name: "title".into(),
                column_type: "text".into(),
                nullable: false,
                ..DbColumnInfo::default()
            }),
            ..SchemaChange::default()
        }];
        let sql = generate_migration(Dialect::MySql, &changes);
        assert!(sql.contains("ALTER TABLE `todos` ADD COLUMN `title` TEXT NOT NULL"));
    }

    #[test]
    fn sql_type_falls_back_when_the_raw_type_is_not_whitelisted() {
        // `character varying(64)` is rejected by the whitelist (as in Go),
        // but the normalized type + length still produce a usable type.
        let varying = DbColumnInfo {
            length: column_length("character varying(64)"),
            ..column("title", "character varying(64)", true)
        };
        assert_eq!(sanitize_type("character varying(64)"), "");
        assert_eq!(sql_type(Dialect::Postgres, &varying), "VARCHAR(64)");
        // A whitelisted raw type wins.
        let varchar = column("title", "varchar(255)", true);
        assert_eq!(sql_type(Dialect::Postgres, &varchar), "varchar(255)");
    }

    #[test]
    fn create_table_sql_is_safe() {
        let table = TableInfo {
            name: "todos".into(),
            primary_key: vec!["id".into()],
            columns: vec![
                DbColumnInfo {
                    name: "id".into(),
                    db_type: "integer".into(),
                    nullable: false,
                    ..DbColumnInfo::default()
                },
                DbColumnInfo {
                    name: "serial".into(),
                    column_type: "text".into(),
                    nullable: false,
                    ..DbColumnInfo::default()
                },
                column("bad;name", "text", true),
            ],
            foreign_keys: vec![ForeignKeyInfo {
                column: "project_id".into(),
                referenced_table: "projects".into(),
                referenced_column: "id".into(),
                name: None,
            }],
        };
        let sql = create_table_sql(Dialect::Postgres, &table);
        assert!(sql.contains("CREATE TABLE \"todos\""), "{sql}");
        assert!(!sql.contains("bad;name"), "{sql}");
        assert!(
            sql.contains("FOREIGN KEY (\"project_id\") REFERENCES \"projects\" (\"id\")"),
            "{sql}"
        );
        assert!(sql.contains("PRIMARY KEY (\"id\")"), "{sql}");

        assert_eq!(
            create_table_sql(
                Dialect::Postgres,
                &TableInfo {
                    name: "x; drop".into(),
                    ..TableInfo::default()
                }
            ),
            ""
        );
    }

    #[test]
    fn sqlite_create_table_uses_an_integer_primary_key() {
        let table = TableInfo {
            name: "notes".into(),
            columns: vec![column("body", "text", true)],
            ..TableInfo::default()
        };
        let sql = create_table_sql(Dialect::Sqlite, &table);
        assert!(sql.contains("id INTEGER PRIMARY KEY"), "{sql}");
        assert!(!sql.contains("BIGSERIAL"), "{sql}");
    }

    #[test]
    fn sanitize_type_whitelists() {
        assert_eq!(sanitize_type("varchar(255); drop table x"), "varchar(255)");
        assert_eq!(
            sanitize_type("timestamp without time zone"),
            "timestamp without time zone"
        );
        // Go's whitelist rejects a size after a multi-word base type.
        assert_eq!(sanitize_type("character varying(64)"), "");
        assert_eq!(sanitize_type("numeric(10, 2)"), "numeric(10, 2)");
        assert_eq!(sanitize_type("text; DROP TABLE x"), "text");
        assert_eq!(sanitize_type(""), "");
        assert_eq!(sanitize_type("text); drop table x --"), "");
    }

    #[test]
    fn permission_keys_follow_the_schema() {
        let resource = Resource {
            resource: "todos".into(),
            label: "Todos".into(),
            ..Resource::default()
        };
        let keys = permission_keys(&resource);
        assert_eq!(keys.len(), 2);
        assert_eq!(keys[0].key, "todos.view");
        assert_eq!(keys[0].action, "view");
        assert_eq!(keys[1].key, "todos.manage");
        assert_eq!(keys[1].action, "manage");

        let resource = Resource {
            permissions: Permissions {
                view: Some("todos.todos.view".into()),
                manage: Some("todos.todos.manage".into()),
                ..Permissions::default()
            },
            ..resource
        };
        let keys = permission_keys(&resource);
        assert_eq!(keys[0].key, "todos.todos.view");
        assert_eq!(keys[1].key, "todos.todos.manage");

        // An empty key is "not declared", as the loader normalizes it.
        let resource = Resource {
            permissions: Permissions {
                view: Some(String::new()),
                manage: Some(String::new()),
                ..Permissions::default()
            },
            ..resource
        };
        let keys = permission_keys(&resource);
        assert_eq!(keys[0].key, "todos.view");
        assert_eq!(keys[1].key, "todos.manage");
    }

    #[test]
    fn file_names_are_sanitized() {
        assert_eq!(safe_resource_file_name("Todos"), "todos");
        assert_eq!(safe_resource_file_name("../evil/name"), "___evil_name");
        assert_eq!(safe_resource_file_name("a b-c_d"), "a_b-c_d");
    }

    #[test]
    fn model_stub_names_the_struct() {
        let resource = Resource {
            resource: "sensor_readings".into(),
            table: "sensor_readings".into(),
            label: "Sensor readings".into(),
            ..Resource::default()
        };
        let model = generate_model(&resource);
        assert!(model.contains("pub struct SensorReadings"), "{model}");
        assert!(model.contains("table sensor_readings"), "{model}");
    }

    #[test]
    fn dialect_parsing() {
        assert_eq!(Dialect::parse(""), Dialect::Postgres);
        assert_eq!(Dialect::parse("mysql"), Dialect::MySql);
        assert_eq!(Dialect::parse("MariaDB"), Dialect::MySql);
        assert_eq!(Dialect::parse("sqlite"), Dialect::Sqlite);
        assert_eq!(Dialect::parse("postgres"), Dialect::Postgres);
        assert_eq!(Dialect::parse("nonsense"), Dialect::Postgres);
    }
}
