//! Integration test: the admin routes on a real Laravel application with a
//! SQLite in-memory database, asserted through Inertia's JSON page payload.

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

const TODOS_YAML: &str = r#"
resource: todos
table: todos
label: Todos
icon: list
permissions:
  view: todos.view
  manage: todos.manage
  modelCreate: todos.create
  modelUpdate: todos.update
  modelDelete: todos.delete
customMessages:
  flashCreate: "Todo created."
navigation:
  group: Content
  order: 10
list:
  perPage: 25
  defaultSort: { field: title, dir: asc }
  searchable: [title]
  columns:
    - { name: id, sortable: true }
    - { name: title, sortable: true, searchable: true }
    - { name: done, type: boolean }
  filters:
    - { name: done, type: checkbox }
form:
  fields:
    title: { label: Title, type: text, rules: "required|max:255" }
    done: { label: Done, type: switch, default: false }
    slug: { label: Slug, type: text, rules: "required|max:10" }
    secret: { label: Secret, type: password }
    created_by: { label: Created by, type: text, readonly: true }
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
        "quaestor-rust-routes-{}-{}",
        std::process::id(),
        NEXT.fetch_add(1, Ordering::Relaxed)
    ));
    let _ = std::fs::remove_dir_all(&dir);
    std::fs::create_dir_all(&dir).expect("resource dir");
    std::fs::write(dir.join("todos.yaml"), TODOS_YAML).expect("todos.yaml");
    dir
}

async fn fixture(permissions: &[&str]) -> Fixture {
    let dir = resource_dir();
    let admin =
        Admin::new(SchemaLoader::new(&dir, true)).with_permissions(permissions.iter().copied());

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
            "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT, done BOOLEAN, slug TEXT, secret TEXT, created_by TEXT)",
        )
        .statement()
        .await
        .expect("create table");
    for (id, title, done, slug, secret, created_by) in [
        (1_i64, "alpha", 0_i64, "a", "hunter2", "system"),
        (2, "beta", 1, "b", "hunter2", "system"),
    ] {
        connection
            .query("INSERT INTO todos (id, title, done, slug, secret, created_by) VALUES (?, ?, ?, ?, ?, ?)")
            .bind(id)
            .bind(title)
            .bind(done)
            .bind(slug)
            .bind(secret)
            .bind(created_by)
            .insert()
            .await
            .expect("insert row");
    }

    Fixture { app, dir }
}

#[tokio::test]
async fn index_renders_a_resource_index_page_with_shared_props() {
    let fixture = fixture(&["todos.view", "todos.manage"]).await;
    let response = fixture
        .app
        .get("/admin/todos")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let page = response.json();

    assert_eq!(page["component"], "ResourceIndex");
    let props = &page["props"];
    assert_eq!(props["contractVersion"], 1);
    assert_eq!(props["adminUrl"], "/admin");
    assert_eq!(props["currentUrl"], "/admin/todos");
    assert_eq!(
        props["permissions"],
        serde_json::json!(["todos.view", "todos.manage"])
    );
    assert_eq!(props["navigation"][0]["label"], "Content");
    assert_eq!(props["navigation"][0]["items"][0]["resource"], "todos");
    assert_eq!(props["navigation"][0]["items"][0]["url"], "/admin/todos");

    assert_eq!(props["resource"]["resource"], "todos");
    assert_eq!(props["baseUrl"], "/admin/todos");
    assert_eq!(props["canView"], true);
    assert_eq!(props["canManage"], true);
    assert_eq!(props["records"]["total"], 2);
    assert_eq!(props["records"]["perPage"], 25);
    assert_eq!(props["records"]["currentPage"], 1);
    assert_eq!(props["records"]["lastPage"], 1);
    assert_eq!(props["records"]["data"][0]["title"], "alpha");
    assert_eq!(props["query"]["sort"], "title");
    assert_eq!(props["query"]["dir"], "asc");
}

#[tokio::test]
async fn index_caps_page_size_and_applies_whitelisted_filters() {
    let fixture = fixture(&["todos.view"]).await;
    let response = fixture
        .app
        .get("/admin/todos?perPage=10000&filters[done]=1&filters[evil]=x&sort=password")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let props = &response.json()["props"];

    assert_eq!(props["query"]["perPage"], 500, "perPage is capped");
    assert_eq!(
        props["query"]["sort"], "title",
        "invalid sort falls back to defaultSort"
    );
    assert_eq!(props["records"]["total"], 1, "only the done filter applied");
    assert_eq!(
        props["query"]["filters"],
        serde_json::json!({ "done": "1" })
    );
    assert_eq!(props["canManage"], false, "manage permission not granted");
}

#[tokio::test]
async fn form_pages_render_create_and_edit() {
    let fixture = fixture(&["todos.view", "todos.manage"]).await;

    let response = fixture
        .app
        .get("/admin/todos/create")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let props = &response.json()["props"];
    assert_eq!(response.json()["component"], "ResourceForm");
    assert_eq!(props["mode"], "create");
    assert_eq!(props["method"], "post");
    assert_eq!(props["submitUrl"], "/admin/todos");
    assert_eq!(props["record"], serde_json::Value::Null);

    let response = fixture
        .app
        .get("/admin/todos/2/edit")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let page = response.json();
    assert_eq!(page["component"], "ResourceForm");
    assert_eq!(page["props"]["mode"], "edit");
    assert_eq!(page["props"]["method"], "put");
    assert_eq!(page["props"]["submitUrl"], "/admin/todos/2");
    assert_eq!(page["props"]["record"]["title"], "beta");
}

#[tokio::test]
async fn unknown_resource_and_missing_record_are_404() {
    let fixture = fixture(&["todos.view"]).await;
    fixture
        .app
        .get("/admin/nope")
        .header("X-Inertia", "true")
        .await
        .assert_not_found();
    fixture
        .app
        .get("/admin/todos/99/edit")
        .header("X-Inertia", "true")
        .await
        .assert_not_found();
    fixture
        .app
        .get("/admin/todos/not-a-number/edit")
        .header("X-Inertia", "true")
        .await
        .assert_not_found();
}

/// One row from a raw SQL query, for asserting what a write really stored.
async fn db_row(fixture: &Fixture, sql: &str) -> laravel::db::Row {
    let manager = fixture.app.resolve::<DatabaseManager>().await;
    let connection = manager.default_connection().expect("default connection");
    connection
        .query(laravel::db::AssertSqlSafe(sql.to_owned()))
        .select_one()
        .await
        .expect("query")
        .expect("one row")
}

fn text(row: &laravel::db::Row, column: &str) -> Option<String> {
    row.try_get::<Option<String>>(column).expect("decode")
}

#[tokio::test]
async fn store_creates_a_record_and_redirects_with_a_flash_message() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    let response = fixture
        .app
        .post("/admin/todos")
        .form(serde_json::json!({ "title": "gamma", "slug": "g", "done": "1" }))
        .await;
    response.assert_status(303);
    response.assert_redirect_to("/admin/todos");

    let row = db_row(
        &fixture,
        "SELECT title, slug, done FROM todos WHERE title = 'gamma'",
    )
    .await;
    assert_eq!(text(&row, "title").as_deref(), Some("gamma"));
    assert_eq!(text(&row, "slug").as_deref(), Some("g"));

    // The flash message rides the session to the next page, where the UI reads it.
    let page = fixture
        .app
        .get("/admin/todos")
        .header("X-Inertia", "true")
        .with_cookies_from(&response)
        .await;
    page.assert_ok();
    assert_eq!(page.json()["flash"]["success"], "Todo created.");
}

#[tokio::test]
async fn store_rejects_invalid_input_with_422_errors() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    let response = fixture
        .app
        .post("/admin/todos")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "title": "", "slug": "way-too-long-slug" }))
        .await;
    response.assert_status(422);
    let errors = &response.json()["errors"];
    assert!(errors["title"].as_str().is_some_and(|m| !m.is_empty()));
    assert!(errors["slug"].as_str().is_some_and(|m| !m.is_empty()));

    let count = db_row(&fixture, "SELECT COUNT(*) AS n FROM todos").await;
    assert_eq!(
        count.try_get::<Option<i64>>("n").unwrap(),
        Some(2),
        "nothing was inserted"
    );
}

#[tokio::test]
async fn store_requires_the_model_create_permission() {
    let fixture = fixture(&["todos.manage"]).await;
    fixture
        .app
        .post("/admin/todos")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "title": "gamma", "slug": "g" }))
        .await
        .assert_forbidden();
}

#[tokio::test]
async fn update_changes_a_record_and_keeps_unwritable_columns() {
    let fixture = fixture(&["todos.manage", "todos.update"]).await;
    let response = fixture
        .app
        .put("/admin/todos/1")
        .form(serde_json::json!({
            "title": "alpha-2",
            "slug": "a2",
            "secret": "",
            "created_by": "hacker",
        }))
        .await;
    response.assert_status(303);
    response.assert_redirect_to("/admin/todos");

    let row = db_row(
        &fixture,
        "SELECT title, secret, created_by FROM todos WHERE id = 1",
    )
    .await;
    assert_eq!(text(&row, "title").as_deref(), Some("alpha-2"));
    assert_eq!(
        text(&row, "secret").as_deref(),
        Some("hunter2"),
        "an untouched password widget must not erase the stored secret"
    );
    assert_eq!(
        text(&row, "created_by").as_deref(),
        Some("system"),
        "a read-only field is never written from request data"
    );

    // A deliberate password value is written.
    fixture
        .app
        .put("/admin/todos/1")
        .form(serde_json::json!({ "title": "alpha-2", "slug": "a2", "secret": "new-secret" }))
        .await
        .assert_status(303);
    let row = db_row(&fixture, "SELECT secret FROM todos WHERE id = 1").await;
    assert_eq!(text(&row, "secret").as_deref(), Some("new-secret"));
}

#[tokio::test]
async fn update_requires_the_model_update_permission_and_an_existing_record() {
    let allowed = fixture(&["todos.manage", "todos.update"]).await;
    allowed
        .app
        .put("/admin/todos/99")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "title": "x", "slug": "x" }))
        .await
        .assert_not_found();
    allowed
        .app
        .patch("/admin/todos/not-a-number")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "title": "x", "slug": "x" }))
        .await
        .assert_not_found();

    let restricted = fixture(&["todos.manage"]).await;
    restricted
        .app
        .put("/admin/todos/1")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "title": "x", "slug": "x" }))
        .await
        .assert_forbidden();
}

#[tokio::test]
async fn destroy_deletes_a_record() {
    let allowed = fixture(&["todos.manage", "todos.delete"]).await;
    let response = allowed.app.delete("/admin/todos/2").await;
    response.assert_status(303);
    response.assert_redirect_to("/admin/todos");

    let remaining = db_row(&allowed, "SELECT COUNT(*) AS n FROM todos").await;
    assert_eq!(remaining.try_get::<Option<i64>>("n").unwrap(), Some(1));

    allowed
        .app
        .delete("/admin/todos/2")
        .header("X-Inertia", "true")
        .await
        .assert_not_found();

    let restricted = fixture(&["todos.manage"]).await;
    restricted
        .app
        .delete("/admin/todos/1")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();
}

#[tokio::test]
async fn writes_require_a_known_resource() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    fixture
        .app
        .post("/admin/nope")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "title": "x" }))
        .await
        .assert_not_found();
}
