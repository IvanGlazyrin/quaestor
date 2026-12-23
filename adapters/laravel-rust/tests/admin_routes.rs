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
        .query("CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT, done BOOLEAN)")
        .statement()
        .await
        .expect("create table");
    for (id, title, done) in [(1_i64, "alpha", 0_i64), (2, "beta", 1)] {
        connection
            .query("INSERT INTO todos (id, title, done) VALUES (?, ?, ?)")
            .bind(id)
            .bind(title)
            .bind(done)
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
