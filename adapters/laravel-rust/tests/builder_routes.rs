//! Integration test: the dev-only Builder page and API on a real Laravel
//! application with a SQLite in-memory database.

use std::path::PathBuf;
use std::sync::atomic::{AtomicUsize, Ordering};

use laravel::Application;
use laravel::config::Env;
use laravel::config::database::ConnectionConfig;
use laravel::config::session::Driver;
use laravel::crypt::{Cipher, Encrypter};
use laravel::db::DatabaseManager;
use laravel::testing::MakesHttpRequests;
use quaestor_laravel_rust::{Admin, SchemaLoader};
use serde_json::{Value, json};

const TODOS_YAML: &str = r#"
resource: todos
table: todos
label: Todos
icon: list
permissions:
  view: todos.view
  manage: todos.manage
navigation:
  group: Content
  order: 10
list:
  searchable: [title]
  columns:
    - { name: id, sortable: true }
    - { name: title, sortable: true, searchable: true }
  filters:
    - { name: done, type: checkbox }
form:
  fields:
    title: { label: Title, type: text, rules: "required|max:255" }
    done: { label: Done, type: switch }
"#;

struct Fixture {
    app: Application,
    dir: PathBuf,
}

impl Drop for Fixture {
    fn drop(&mut self) {
        let _ = std::fs::remove_dir_all(&self.dir);
    }
}

fn resource_dir() -> PathBuf {
    static NEXT: AtomicUsize = AtomicUsize::new(0);
    let dir = std::env::temp_dir().join(format!(
        "quaestor-rust-builder-{}-{}",
        std::process::id(),
        NEXT.fetch_add(1, Ordering::Relaxed)
    ));
    let _ = std::fs::remove_dir_all(&dir);
    std::fs::create_dir_all(&dir).expect("resource dir");
    std::fs::write(dir.join("todos.yaml"), TODOS_YAML).expect("todos.yaml");
    dir
}

async fn fixture(permissions: &[&str], dev: bool) -> Fixture {
    let dir = resource_dir();
    let admin =
        Admin::new(SchemaLoader::new(&dir, dev)).with_permissions(permissions.iter().copied());

    let app = Application::configure()
        .replace_env(Env::default())
        .with_config(move |config, _| {
            config.app.key = Some(Encrypter::generate_key(Cipher::Aes256Cbc));
            config.session.driver = Driver::Memory;
            config.database.default = "primary".into();
            let mut connection = ConnectionConfig::new("sqlite::memory:");
            connection.max_connections = 1;
            config
                .database
                .connections
                .insert("primary".into(), connection);
        })
        .with_routing(move |routing, _| {
            routing.web(move |route| admin.routes(route));
        })
        .create();

    let manager = app.resolve::<DatabaseManager>().await;
    let connection = manager.default_connection().expect("default connection");
    connection
        .query(
            "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT NOT NULL, done BOOLEAN NOT NULL DEFAULT 0)",
        )
        .statement()
        .await
        .expect("create table");

    Fixture { app, dir }
}

/// A scalar from a raw SQL query, for asserting what the Builder really did.
async fn scalar(fixture: &Fixture, sql: &str) -> i64 {
    let manager = fixture.app.resolve::<DatabaseManager>().await;
    let connection = manager.default_connection().expect("default connection");
    connection
        .query(laravel::db::AssertSqlSafe(sql.to_owned()))
        .scalar::<i64>()
        .await
        .expect("query")
        .unwrap_or(0)
}

fn find_table<'a>(tables: &'a Value, name: &str) -> &'a Value {
    tables
        .as_array()
        .expect("tables array")
        .iter()
        .find(|table| table["name"] == name)
        .unwrap_or_else(|| panic!("table {name} missing from {tables}"))
}

fn find_column<'a>(table: &'a Value, name: &str) -> &'a Value {
    table["columns"]
        .as_array()
        .expect("columns array")
        .iter()
        .find(|column| column["name"] == name)
        .unwrap_or_else(|| panic!("column {name} missing from {table}"))
}

#[tokio::test]
async fn builder_page_exposes_tables_resources_and_navigation() {
    let fixture = fixture(&["todos.view"], true).await;
    let response = fixture
        .app
        .get("/admin/builder")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let page = response.json();
    assert_eq!(page["component"], "Builder");

    let props = &page["props"];
    assert_eq!(props["environment"], "local");
    assert_eq!(props["baseUrl"], "/admin");
    assert_eq!(props["tab"], "");
    assert_eq!(props["permissionKeys"], json!([]));
    assert_eq!(props["pendingChanges"], json!([]));

    // The Database tab's initial table list, introspected from SQLite.
    let todos = find_table(&props["tables"], "todos");
    assert_eq!(todos["primaryKey"], json!(["id"]));
    let id = find_column(todos, "id");
    assert_eq!(id["dbType"], "INTEGER");
    assert_eq!(id["type"], "number");
    assert_eq!(id["primary"], true);
    let title = find_column(todos, "title");
    assert_eq!(title["type"], "text");
    assert_eq!(title["nullable"], false);
    let done = find_column(todos, "done");
    assert_eq!(done["type"], "switch");
    assert_eq!(done["nullable"], false);

    // The Resource tab reads the loaded YAML schemas...
    let resources = props["resources"].as_array().expect("resources array");
    assert!(
        resources
            .iter()
            .any(|resource| resource["resource"] == "todos")
    );

    // ...and the Navigation tab reads the navigation tree.
    let navigation = props["navigation"].as_array().expect("navigation array");
    assert!(navigation.iter().any(|group| group["label"] == "Content"));
}

#[tokio::test]
async fn builder_tab_query_selects_the_tab() {
    let fixture = fixture(&[], true).await;
    let response = fixture
        .app
        .get("/admin/builder?tab=resource")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    assert_eq!(response.json()["props"]["tab"], "resource");
}

#[tokio::test]
async fn builder_routes_are_dev_only() {
    let fixture = fixture(&[], false).await;

    fixture
        .app
        .get("/admin/builder")
        .header("X-Inertia", "true")
        .await
        .assert_not_found();
    // Like Go, a builder path can also answer 405 when it matches a
    // non-builder route pattern of another method; what matters is that no
    // builder data is ever served outside dev mode.
    let response = fixture.app.get("/admin/builder/tables").await;
    assert!(
        matches!(response.status().as_u16(), 404 | 405),
        "builder tables in production -> {}",
        response.status()
    );
    // Like Go, a mutation path can also answer 405 when it matches a
    // non-builder route pattern of another method.
    let response = fixture
        .app
        .post("/admin/builder/diff")
        .json(json!({ "current": {}, "desired": {} }))
        .await;
    assert!(
        matches!(response.status().as_u16(), 404 | 405),
        "builder diff in production -> {}",
        response.status()
    );
    let response = fixture
        .app
        .post("/admin/builder/resource")
        .json(json!({ "resource": "widgets", "table": "todos", "label": "Widgets" }))
        .await;
    assert!(
        matches!(response.status().as_u16(), 404 | 405),
        "builder resource in production -> {}",
        response.status()
    );

    // Nothing was written in production mode.
    assert!(!fixture.dir.join("widgets.yaml").exists());
}

#[tokio::test]
async fn tables_and_introspect_read_the_database_schema() {
    let fixture = fixture(&[], true).await;

    let response = fixture.app.get("/admin/builder/tables").await;
    response.assert_ok();
    let tables = response.json()["tables"].clone();
    let todos = find_table(&tables, "todos");
    assert_eq!(todos["primaryKey"], json!(["id"]));
    assert_eq!(find_column(todos, "title")["dbType"], "TEXT");

    let response = fixture
        .app
        .post("/admin/builder/introspect")
        .json(json!({ "name": "todos" }))
        .await;
    response.assert_ok();
    let table = response.json();
    assert_eq!(table["name"], "todos");
    assert_eq!(find_column(&table, "title")["type"], "text");
    assert_eq!(find_column(&table, "done")["type"], "switch");

    // An invalid identifier never reaches SQL.
    fixture
        .app
        .post("/admin/builder/introspect")
        .json(json!({ "name": "todos; drop table todos" }))
        .await
        .assert_status(400);
    // A missing table has no columns.
    let response = fixture
        .app
        .post("/admin/builder/introspect")
        .json(json!({ "name": "missing" }))
        .await;
    response.assert_ok();
    assert_eq!(response.json()["columns"], json!([]));

    // A malformed body is a client error, not a panic.
    fixture
        .app
        .post("/admin/builder/introspect")
        .json(json!({ "name": 5 }))
        .await
        .assert_status(400);
}

#[tokio::test]
async fn diff_and_migration_match_the_go_shapes() {
    let fixture = fixture(&[], true).await;

    let response = fixture
        .app
        .post("/admin/builder/diff")
        .json(json!({
            "current": { "name": "todos", "columns": [
                { "name": "id", "dbType": "integer", "nullable": false },
                { "name": "serial", "dbType": "varchar", "nullable": false },
                { "name": "old", "dbType": "text", "nullable": true }
            ]},
            "desired": { "name": "todos", "columns": [
                { "name": "id", "dbType": "integer", "nullable": false },
                { "name": "serial", "dbType": "varchar", "nullable": true },
                { "name": "location", "dbType": "text", "nullable": true }
            ]}
        }))
        .await;
    response.assert_ok();
    let changes = response.json()["changes"].clone();
    let changes = changes.as_array().expect("changes array");
    assert!(
        changes
            .iter()
            .any(|change| change["type"] == "add_column" && change["column"]["name"] == "location")
    );
    assert!(
        changes
            .iter()
            .any(|change| change["type"] == "drop_column" && change["column"]["name"] == "old")
    );
    assert!(
        changes
            .iter()
            .any(|change| change["type"] == "alter_column" && change["column"]["name"] == "serial")
    );

    // PostgreSQL SQL from a diff.
    let response = fixture
        .app
        .post("/admin/builder/migration")
        .json(json!({
            "dialect": "postgres",
            "changes": [{ "type": "add_column", "table": "todos",
                "column": { "name": "serial", "dbType": "varchar", "nullable": false } }]
        }))
        .await;
    response.assert_ok();
    let sql = response.json()["sql"].as_str().unwrap().to_owned();
    assert!(
        sql.contains("ALTER TABLE \"todos\" ADD COLUMN \"serial\" varchar NOT NULL"),
        "{sql}"
    );

    // MySQL quotes with backticks; the request dialect wins.
    let response = fixture
        .app
        .post("/admin/builder/migration")
        .json(json!({
            "dialect": "mysql",
            "changes": [{ "type": "add_column", "table": "todos",
                "column": { "name": "serial", "dbType": "varchar", "nullable": true } }]
        }))
        .await;
    let sql = response.json()["sql"].as_str().unwrap().to_owned();
    assert!(
        sql.contains("ALTER TABLE `todos` ADD COLUMN `serial`"),
        "{sql}"
    );

    // Without a dialect the connection's driver decides: SQLite here.
    let response = fixture
        .app
        .post("/admin/builder/migration")
        .json(json!({
            "changes": [{ "type": "add_column", "table": "todos",
                "column": { "name": "note", "dbType": "text", "nullable": true } }]
        }))
        .await;
    let sql = response.json()["sql"].as_str().unwrap().to_owned();
    assert!(
        sql.contains("ALTER TABLE \"todos\" ADD COLUMN \"note\" text"),
        "{sql}"
    );

    // Injection attempts are dropped, never interpolated.
    let response = fixture
        .app
        .post("/admin/builder/migration")
        .json(json!({
            "dialect": "postgres",
            "changes": [
                { "type": "add_column", "table": "todos; drop table todos",
                  "column": { "name": "x", "dbType": "text" } },
                { "type": "add_column", "table": "todos",
                  "column": { "name": "x; drop table todos", "dbType": "text" } }
            ]
        }))
        .await;
    let sql = response.json()["sql"].as_str().unwrap().to_owned();
    assert!(!sql.to_uppercase().contains("DROP TABLE"), "{sql}");
    assert_eq!(sql, "");
}

#[tokio::test]
async fn create_table_generates_sql_without_apply() {
    let fixture = fixture(&[], true).await;

    let response = fixture
        .app
        .post("/admin/builder/table")
        .json(json!({
            "table": { "name": "sensors", "columns": [
                { "name": "serial", "dbType": "TEXT", "type": "text", "nullable": false }
            ]},
            "apply": false
        }))
        .await;
    response.assert_ok();
    let payload = response.json();
    assert_eq!(payload["applied"], false);
    assert!(
        payload["sql"]
            .as_str()
            .unwrap()
            .contains("CREATE TABLE \"sensors\""),
        "{payload}"
    );
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'sensors'"
        )
        .await,
        0,
        "apply: false must not touch the database"
    );

    // An invalid table name generates nothing.
    fixture
        .app
        .post("/admin/builder/table")
        .json(json!({ "table": { "name": "x; drop table todos" }, "apply": false }))
        .await
        .assert_status(400);
}

#[tokio::test]
async fn apply_requires_loopback_or_the_builder_permission() {
    let base = fixture(&[], true).await;

    // Non-loopback without the permission: refused before touching the DB.
    base.app
        .post("/admin/builder/apply")
        .with_ip(std::net::Ipv4Addr::new(203, 0, 113, 5))
        .json(
            json!({ "changes": [{ "type": "add_column", "table": "probe_refused",
            "column": { "name": "x", "dbType": "TEXT" } }] }),
        )
        .await
        .assert_forbidden();
    assert_eq!(
        scalar(
            &base,
            "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'probe_refused'"
        )
        .await,
        0
    );

    // The test client is loopback by default: allowed in dev.
    let response = base
        .app
        .post("/admin/builder/apply")
        .json(
            json!({ "changes": [{ "type": "add_column", "table": "todos",
            "column": { "name": "score", "dbType": "INTEGER", "nullable": true } }] }),
        )
        .await;
    response.assert_ok();
    assert_eq!(response.json()["applied"], true);
    assert_eq!(
        scalar(
            &base,
            "SELECT COUNT(*) FROM pragma_table_info('todos') WHERE name = 'score'"
        )
        .await,
        1
    );

    // A non-loopback client with builder.apply is allowed.
    let permitted = fixture(&["builder.apply"], true).await;
    permitted
        .app
        .post("/admin/builder/apply")
        .with_ip(std::net::Ipv4Addr::new(203, 0, 113, 5))
        .json(
            json!({ "changes": [{ "type": "add_column", "table": "todos",
            "column": { "name": "flag", "dbType": "TEXT", "nullable": true } }] }),
        )
        .await
        .assert_ok();

    // Any other granted permission does not open the guard.
    let denied = fixture(&["todos.manage"], true).await;
    denied
        .app
        .post("/admin/builder/apply")
        .with_ip(std::net::Ipv4Addr::new(203, 0, 113, 5))
        .json(
            json!({ "changes": [{ "type": "add_column", "table": "todos",
            "column": { "name": "nope", "dbType": "TEXT" } }] }),
        )
        .await
        .assert_forbidden();

    // An empty diff is a client error.
    base.app
        .post("/admin/builder/apply")
        .json(json!({ "changes": [] }))
        .await
        .assert_status(400);
}

#[tokio::test]
async fn create_table_apply_runs_the_sql() {
    let fixture = fixture(&[], true).await;
    let response = fixture
        .app
        .post("/admin/builder/table")
        .json(json!({
            "table": { "name": "sensors", "columns": [
                { "name": "serial", "dbType": "TEXT", "type": "text", "nullable": false }
            ]},
            "apply": true
        }))
        .await;
    response.assert_ok();
    assert_eq!(response.json()["applied"], true);
    assert_eq!(
        scalar(&fixture, "SELECT COUNT(*) FROM sensors").await,
        0,
        "table sensors exists and is empty"
    );
}

#[tokio::test]
async fn save_resource_writes_yaml_only_and_reloads_the_crud() {
    let fixture = fixture(&[], true).await;
    let response = fixture
        .app
        .post("/admin/builder/resource")
        .json(json!({
            "resource": "widgets",
            "table": "todos",
            "label": "Widgets",
            "form": { "fields": { "title": { "type": "text", "rules": "required" } } },
            "list": { "columns": [{ "name": "id", "sortable": true }] }
        }))
        .await;
    response.assert_ok();
    let payload = response.json();
    assert_eq!(payload["saved"], true);
    assert_eq!(payload["yamlSourceOfTruth"], true);
    assert_eq!(payload["crudUrl"], "/admin/widgets");
    let path = payload["path"].as_str().expect("path");
    assert!(path.ends_with("widgets.yaml"), "{path}");

    // YAML is the only store: the file exists and parses.
    let yaml = std::fs::read_to_string(fixture.dir.join("widgets.yaml")).expect("widgets.yaml");
    assert!(yaml.contains("resource: widgets"), "{yaml}");
    assert!(yaml.contains("Widgets"), "{yaml}");

    // The loader was reloaded: the new resource is immediately a CRUD page.
    fixture
        .app
        .get("/admin/widgets")
        .header("X-Inertia", "true")
        .await
        .assert_ok();

    // An invalid resource is refused and nothing is written.
    fixture
        .app
        .post("/admin/builder/resource")
        .json(json!({ "resource": "../bad;name", "table": "x", "label": "X" }))
        .await
        .assert_status(400);
    assert!(!fixture.dir.join("__bad_name.yaml").exists());
}

#[tokio::test]
async fn permissions_and_model_endpoints_follow_the_schema() {
    let fixture = fixture(&[], true).await;

    let response = fixture
        .app
        .post("/admin/builder/permissions")
        .json(json!({ "resource": "todos", "label": "Todos", "permissions": {} }))
        .await;
    response.assert_ok();
    let permissions = response.json()["permissions"].clone();
    assert_eq!(permissions[0]["key"], "todos.view");
    assert_eq!(permissions[0]["action"], "view");
    assert_eq!(permissions[1]["key"], "todos.manage");
    assert_eq!(permissions[1]["action"], "manage");
    assert!(
        permissions[0]["label"]
            .as_str()
            .is_some_and(|label| label.contains("Todos"))
    );

    // Explicit keys win.
    let response = fixture
        .app
        .post("/admin/builder/permissions")
        .json(json!({ "resource": "todos", "label": "Todos",
            "permissions": { "view": "todos.todos.view", "manage": "todos.todos.manage" } }))
        .await;
    let permissions = response.json()["permissions"].clone();
    assert_eq!(permissions[0]["key"], "todos.todos.view");
    assert_eq!(permissions[1]["key"], "todos.todos.manage");

    // Model stub: Rust source, named after the resource.
    let response = fixture
        .app
        .post("/admin/builder/model")
        .json(json!({ "resource": "sensor_readings", "table": "sensor_readings", "label": "Sensors" }))
        .await;
    response.assert_ok();
    let payload = response.json();
    assert_eq!(payload["filename"], "sensor_readings.rs");
    assert!(
        payload["model"]
            .as_str()
            .unwrap()
            .contains("pub struct SensorReadings"),
        "{payload}"
    );

    // An invalid resource is a 400, not a stub.
    fixture
        .app
        .post("/admin/builder/model")
        .json(json!({ "resource": "bad;name", "table": "x", "label": "X" }))
        .await
        .assert_status(400);
}
