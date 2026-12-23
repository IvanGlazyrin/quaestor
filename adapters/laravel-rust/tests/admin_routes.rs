//! Integration test: the admin routes on a real Laravel application with a
//! SQLite in-memory database, asserted through Inertia's JSON page payload.

use std::path::PathBuf;
use std::sync::atomic::{AtomicUsize, Ordering};

use laravel::Application;
use laravel::config::Env;
use laravel::config::database::ConnectionConfig;
use laravel::config::filesystems::LocalDisk;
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
    token: { label: Token, type: hidden }
    update_only: { label: Update only, type: text, updateOnly: true }
    create_only: { label: Create only, type: text, createOnly: true }
    created_by: { label: Created by, type: text, readonly: true, default: system }
    stamp: { label: Stamp, type: text, readonly: true, default: "virtual" }
    meta:
      label: Meta
      type: repeater
      minItems: 1
      form:
        qty: { label: Qty, type: number, rules: "required|integer" }
        note: { label: Note, type: text, rules: "max:3" }
    profile:
      label: Profile
      type: nestedform
      form:
        bio: { label: Bio, type: text, rules: "max:5" }
        secret: { label: Secret, type: text, hidden: true, rules: "required" }
    created_note: { label: Created note, type: text, createOnly: true }
    updated_note: { label: Updated note, type: text, updateOnly: true }
    internal: { label: Internal, type: text, hidden: true, rules: "max:3" }
    document: { label: Document, type: fileupload, accept: ".pdf", maxSize: 1 }
    image: { label: Image, type: fileupload, accept: "image/*" }
"#;

const AUDITS_YAML: &str = r#"
resource: audits
table: todos
label: Audits
permissions:
  view: audits.view
  modelView: audits.modelView
"#;

/// A resource that declares its permission keys but leaves them empty: an
/// empty key is open, not a required empty permission.
const OPEN_YAML: &str = r#"
resource: open
table: todos
label: Open
permissions:
  view: ""
  manage: ""
  modelView: ""
  modelCreate: ""
"#;

/// A form whose only field is never read back: a submission that leaves it
/// empty passes validation but has nothing to write.
const VAULT_YAML: &str = r#"
resource: vault
table: todos
label: Vault
form:
  fields:
    secret: { label: Secret, type: password }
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
    std::fs::write(dir.join("audits.yaml"), AUDITS_YAML).expect("audits.yaml");
    std::fs::write(dir.join("open.yaml"), OPEN_YAML).expect("open.yaml");
    std::fs::write(dir.join("vault.yaml"), VAULT_YAML).expect("vault.yaml");
    dir
}

async fn fixture(permissions: &[&str]) -> Fixture {
    fixture_with(permissions, |admin| admin).await
}

async fn fixture_with(permissions: &[&str], configure: impl FnOnce(Admin) -> Admin) -> Fixture {
    let dir = resource_dir();
    let upload_root = dir.join("uploads-disk");
    std::fs::create_dir_all(&upload_root).expect("upload dir");
    let admin = configure(
        Admin::new(SchemaLoader::new(&dir, true))
            .with_permissions(permissions.iter().copied())
            .with_upload_disk("uploads"),
    );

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
            config
                .filesystems
                .add_disk("uploads", LocalDisk::new(&upload_root));
        })
        .with_routing(move |routing, _| {
            routing.web(move |route| admin.routes(route));
        })
        .create();

    let manager = app.resolve::<DatabaseManager>().await;
    let connection = manager.default_connection().expect("default connection");
    connection
        .query(
            "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT, done BOOLEAN, slug TEXT, secret TEXT, created_by TEXT, meta TEXT, profile TEXT, created_note TEXT, updated_note TEXT, internal TEXT)",
        )
        .statement()
        .await
        .expect("create table");
    for (id, title, done, slug, secret, created_by) in [
        (1_i64, "alpha", 0_i64, "a", "hunter2", "system"),
        (2, "beta", 1, "b", "hunter2", "system"),
    ] {
        connection
            .query("INSERT INTO todos (id, title, done, slug, secret, created_by, internal) VALUES (?, ?, ?, ?, ?, ?, 'classified')")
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
    let content = props["navigation"]
        .as_array()
        .unwrap()
        .iter()
        .find(|group| group["label"] == "Content")
        .expect("Content group");
    assert_eq!(content["items"][0]["resource"], "todos");
    assert_eq!(content["items"][0]["url"], "/admin/todos");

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
    let fixture = fixture(&["todos.view", "todos.manage", "todos.create", "todos.update"]).await;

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
async fn edit_form_omits_never_read_columns() {
    let fixture = fixture(&["todos.view", "todos.manage", "todos.update"]).await;
    let response = fixture
        .app
        .get("/admin/todos/2/edit")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let record = &response.json()["props"]["record"];
    assert_eq!(record["title"], "beta", "ordinary columns stay");
    assert!(
        record.get("secret").is_none(),
        "a password column is never sent to the form: {record}"
    );
    assert!(
        record.get("internal").is_none(),
        "a hidden field is never sent to the form: {record}"
    );
}

#[tokio::test]
async fn unknown_resource_and_missing_record_are_404() {
    let fixture = fixture(&["todos.view", "todos.manage", "todos.update"]).await;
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
    let fixture = fixture(&["todos.view", "todos.manage", "todos.create"]).await;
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
async fn writes_respect_the_mode_of_each_field() {
    let fixture = fixture(&["todos.manage", "todos.create", "todos.update"]).await;
    fixture
        .app
        .post("/admin/todos")
        .form(serde_json::json!({
            "title": "mode",
            "slug": "m",
            "created_note": "on-create",
            "updated_note": "not-on-create",
        }))
        .await
        .assert_status(303);
    let row = db_row(
        &fixture,
        "SELECT created_note, updated_note FROM todos WHERE title = 'mode'",
    )
    .await;
    assert_eq!(text(&row, "created_note").as_deref(), Some("on-create"));
    assert_eq!(
        text(&row, "updated_note"),
        None,
        "an updateOnly field is not stored on create"
    );

    fixture
        .app
        .put("/admin/todos/1")
        .form(serde_json::json!({
            "title": "alpha",
            "slug": "a",
            "created_note": "not-on-update",
            "updated_note": "on-update",
        }))
        .await
        .assert_status(303);
    let row = db_row(
        &fixture,
        "SELECT created_note, updated_note FROM todos WHERE id = 1",
    )
    .await;
    assert_eq!(
        text(&row, "created_note"),
        None,
        "a createOnly field is not stored on update"
    );
    assert_eq!(text(&row, "updated_note").as_deref(), Some("on-update"));
}

#[tokio::test]
async fn hidden_fields_are_written_without_validation() {
    // Parity with Go/October: `hidden` is presentation, not a write boundary.
    // Validation skips hidden fields, so the submitted value is stored even
    // though `internal` declares `max:3` - a schema must use `readonly` for a
    // server-owned column (see README).
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    fixture
        .app
        .post("/admin/todos")
        .form(serde_json::json!({
            "title": "hidden-write",
            "slug": "h",
            "internal": "way-too-long",
        }))
        .await
        .assert_status(303);
    let row = db_row(
        &fixture,
        "SELECT internal FROM todos WHERE title = 'hidden-write'",
    )
    .await;
    assert_eq!(text(&row, "internal").as_deref(), Some("way-too-long"));
}

#[tokio::test]
async fn writes_with_no_writable_columns_do_not_report_success() {
    let fixture = fixture(&[]).await;

    // The only submitted field is a never-read widget with an empty value:
    // validation passes, but there is nothing to insert.
    let response = fixture
        .app
        .post("/admin/vault")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "secret": "" }))
        .await;
    response.assert_status(422);
    assert!(
        response.json()["errors"]["_form"]
            .as_str()
            .is_some_and(|message| !message.is_empty()),
        "{}",
        response.json()
    );
    let count = db_row(&fixture, "SELECT COUNT(*) AS n FROM todos").await;
    assert_eq!(count.try_get::<Option<i64>>("n").unwrap(), Some(2));

    let response = fixture
        .app
        .put("/admin/vault/1")
        .header("X-Inertia", "true")
        .form(serde_json::json!({ "secret": "" }))
        .await;
    response.assert_status(422);
    assert!(
        response.json()["errors"]["_form"]
            .as_str()
            .is_some_and(|message| !message.is_empty()),
        "{}",
        response.json()
    );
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

#[tokio::test]
async fn read_routes_require_view_and_model_view() {
    let no_view = fixture(&[]).await;
    no_view
        .app
        .get("/admin/todos")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();

    let audits = fixture(&["audits.view"]).await;
    audits
        .app
        .get("/admin/audits")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();

    let allowed = fixture(&["audits.view", "audits.modelView"]).await;
    allowed
        .app
        .get("/admin/audits")
        .header("X-Inertia", "true")
        .await
        .assert_ok();
}

#[tokio::test]
async fn empty_permission_keys_are_open() {
    // `view: ""` declares no permission: the Go adapter treats an empty key as
    // open, so the Rust one must too instead of answering 403.
    let fixture = fixture(&[]).await;
    fixture
        .app
        .get("/admin/open")
        .header("X-Inertia", "true")
        .await
        .assert_ok();
}

#[tokio::test]
async fn form_pages_require_manage_and_model_permissions() {
    let manage_only = fixture(&["todos.manage"]).await;
    manage_only
        .app
        .get("/admin/todos/create")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();
    manage_only
        .app
        .get("/admin/todos/1/edit")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();

    let can_create = fixture(&["todos.manage", "todos.create"]).await;
    can_create
        .app
        .get("/admin/todos/create")
        .header("X-Inertia", "true")
        .await
        .assert_ok();
    let can_update = fixture(&["todos.manage", "todos.update"]).await;
    can_update
        .app
        .get("/admin/todos/1/edit")
        .header("X-Inertia", "true")
        .await
        .assert_ok();
}

#[tokio::test]
async fn index_reports_crud_permissions_in_props() {
    let full = fixture(&[
        "todos.view",
        "todos.manage",
        "todos.create",
        "todos.update",
        "todos.delete",
    ])
    .await;
    let response = full
        .app
        .get("/admin/todos")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let props = &response.json()["props"];
    for key in ["canCreate", "canUpdate", "canDelete", "canManage"] {
        assert_eq!(props[key], true, "{key}");
    }

    let restricted = fixture(&["todos.view"]).await;
    let response = restricted
        .app
        .get("/admin/todos")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let props = &response.json()["props"];
    for key in ["canCreate", "canUpdate", "canDelete", "canManage"] {
        assert_eq!(props[key], false, "{key}");
    }
}

#[tokio::test]
async fn create_applies_readonly_defaults_and_drops_virtual_columns() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    fixture
        .app
        .post("/admin/todos")
        .form(serde_json::json!({
            "title": "delta",
            "slug": "d",
            "created_by": "hacker",
        }))
        .await
        .assert_status(303);

    let row = db_row(
        &fixture,
        "SELECT created_by FROM todos WHERE title = 'delta'",
    )
    .await;
    assert_eq!(
        text(&row, "created_by").as_deref(),
        Some("system"),
        "the schema default wins over submitted read-only data"
    );

    // `stamp` has a default but no column: it must be dropped, not break the INSERT.
    let count = db_row(&fixture, "SELECT COUNT(*) AS n FROM todos").await;
    assert_eq!(count.try_get::<Option<i64>>("n").unwrap(), Some(3));
}

#[tokio::test]
async fn nested_form_and_repeater_children_are_validated() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    let response = fixture
        .app
        .post("/admin/todos")
        .header("X-Inertia", "true")
        .json(serde_json::json!({
            "title": "nested",
            "slug": "n",
            "meta": [{ "qty": "", "note": "toolong" }],
            "profile": { "bio": "toolong", "secret": "" },
        }))
        .await;
    response.assert_status(422);
    let errors = &response.json()["errors"];
    assert!(errors["meta.0.qty"].as_str().is_some_and(|m| !m.is_empty()));
    assert!(
        errors["meta.0.note"]
            .as_str()
            .is_some_and(|m| !m.is_empty())
    );
    assert!(
        errors["profile.bio"]
            .as_str()
            .is_some_and(|m| !m.is_empty())
    );
    assert_eq!(
        errors["profile.secret"],
        serde_json::Value::Null,
        "hidden nested fields are not validated"
    );

    let response = fixture
        .app
        .post("/admin/todos")
        .header("X-Inertia", "true")
        .json(serde_json::json!({ "title": "empty", "slug": "e", "meta": [] }))
        .await;
    response.assert_status(422);
    assert!(
        response.json()["errors"]["meta"]
            .as_str()
            .is_some_and(|m| m.contains("минимум 1")),
        "{}",
        response.json()
    );

    fixture
        .app
        .post("/admin/todos")
        .json(serde_json::json!({
            "title": "nested-ok",
            "slug": "ok",
            "meta": [{ "qty": 2, "note": "ok" }],
            "profile": { "bio": "ok" },
        }))
        .await
        .assert_status(303);
}

#[tokio::test]
async fn bulk_delete_removes_selected_records() {
    let first = fixture(&["todos.manage", "todos.delete"]).await;
    let response = first
        .app
        .post("/admin/todos/bulk-delete")
        .json(serde_json::json!({ "ids": [1, 2] }))
        .await;
    response.assert_status(303);
    response.assert_redirect_to("/admin/todos");
    let count = db_row(&first, "SELECT COUNT(*) AS n FROM todos").await;
    assert_eq!(count.try_get::<Option<i64>>("n").unwrap(), Some(0));

    // A comma-separated string works too; an empty selection deletes nothing.
    let second = fixture(&["todos.manage", "todos.delete"]).await;
    second
        .app
        .post("/admin/todos/bulk-delete")
        .json(serde_json::json!({ "ids": "1" }))
        .await
        .assert_status(303);
    let count = db_row(&second, "SELECT COUNT(*) AS n FROM todos").await;
    assert_eq!(count.try_get::<Option<i64>>("n").unwrap(), Some(1));
    second
        .app
        .post("/admin/todos/bulk-delete")
        .json(serde_json::json!({ "ids": [] }))
        .await
        .assert_status(303);
    let count = db_row(&second, "SELECT COUNT(*) AS n FROM todos").await;
    assert_eq!(count.try_get::<Option<i64>>("n").unwrap(), Some(1));

    let restricted = fixture(&["todos.manage"]).await;
    restricted
        .app
        .post("/admin/todos/bulk-delete")
        .json(serde_json::json!({ "ids": [1] }))
        .await
        .assert_forbidden();

    let unmanaged = fixture(&["todos.delete"]).await;
    unmanaged
        .app
        .post("/admin/todos/bulk-delete")
        .json(serde_json::json!({ "ids": [1] }))
        .await
        .assert_forbidden();
}

#[tokio::test]
async fn upload_stores_a_file_and_serves_it_back() {
    let fixture = fixture(&["todos.manage"]).await;
    let response = fixture
        .app
        .post("/admin/upload?resource=todos")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(b"hello upload".to_vec(), "note.txt"),
        )
        .await;
    response.assert_ok();
    let payload = response.json();
    let url = payload["url"].as_str().expect("url");
    assert!(url.starts_with("/_quaestor/uploads/"), "{url}");
    assert_eq!(payload["size"], 12);
    assert!(
        payload["path"]
            .as_str()
            .is_some_and(|path| path.starts_with("uploads/")),
        "{}",
        payload
    );

    let served = fixture.app.get(url).await;
    served.assert_ok();
    assert_eq!(served.text(), "hello upload");

    fixture
        .app
        .get("/_quaestor/uploads/missing.txt")
        .await
        .assert_not_found();
}

#[tokio::test]
async fn upload_requires_manage_for_a_resource_scope() {
    let fixture = fixture(&[]).await;
    fixture
        .app
        .post("/admin/upload?resource=todos")
        .header("X-Inertia", "true")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(b"x".to_vec(), "a.txt"),
        )
        .await
        .assert_forbidden();
    fixture
        .app
        .post("/admin/upload?resource=nope")
        .header("X-Inertia", "true")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(b"x".to_vec(), "a.txt"),
        )
        .await
        .assert_forbidden();

    // Without a resource scope there is nothing to enforce by default.
    fixture
        .app
        .post("/admin/upload")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(b"x".to_vec(), "a.txt"),
        )
        .await
        .assert_ok();
}

#[tokio::test]
async fn serve_upload_enforces_the_upload_permission_and_the_resource_scope() {
    // A configured upload permission also guards reads of stored files.
    let guarded = fixture_with(&[], |admin| admin.with_upload_permission("uploads.manage")).await;
    guarded
        .app
        .get("/_quaestor/uploads/whatever.txt")
        .await
        .assert_forbidden();

    // Granted, the read goes through to the (missing) file: 404, not 403.
    let allowed = fixture_with(&["uploads.manage"], |admin| {
        admin.with_upload_permission("uploads.manage")
    })
    .await;
    allowed
        .app
        .get("/_quaestor/uploads/missing.txt")
        .await
        .assert_not_found();

    // A ?resource= scope requires that resource's manage permission.
    let scoped = fixture(&["todos.manage"]).await;
    let response = scoped
        .app
        .post("/admin/upload")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(b"x".to_vec(), "a.txt"),
        )
        .await;
    response.assert_ok();
    let url = response.json()["url"].as_str().expect("url").to_owned();
    scoped.app.get(&url).await.assert_ok();
    scoped
        .app
        .get(format!("{url}?resource=todos"))
        .await
        .assert_ok();
    scoped
        .app
        .get(format!("{url}?resource=nope"))
        .await
        .assert_forbidden();

    let unscoped = fixture(&[]).await;
    let response = unscoped
        .app
        .post("/admin/upload")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(b"x".to_vec(), "a.txt"),
        )
        .await;
    response.assert_ok();
    let url = response.json()["url"].as_str().expect("url").to_owned();
    unscoped
        .app
        .get(format!("{url}?resource=todos"))
        .await
        .assert_forbidden();
}

#[tokio::test]
async fn upload_ignores_the_client_disk_and_serves_active_types_as_downloads() {
    let fixture = fixture(&["todos.manage"]).await;

    // The client cannot redirect the upload to another disk.
    let response = fixture
        .app
        .post("/admin/upload?resource=todos")
        .form(serde_json::json!({ "disk": "evil" }))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(b"hello".to_vec(), "note.txt"),
        )
        .await;
    response.assert_ok();
    assert_eq!(
        response.json()["disk"],
        "uploads",
        "the configured disk is used, not the submitted one"
    );

    // HTML bytes get an .html name from content detection; serving it must not
    // render it inline in the admin origin (stored XSS).
    let response = fixture
        .app
        .post("/admin/upload?resource=todos")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(
                b"<!DOCTYPE html><script>alert(1)</script>".to_vec(),
                "evil.txt",
            ),
        )
        .await;
    response.assert_ok();
    let payload = response.json();
    let name = payload["name"].as_str().expect("name");
    assert!(
        name.ends_with(".html"),
        "the contents decide the extension: {name}"
    );
    let served = fixture.app.get(payload["url"].as_str().expect("url")).await;
    served.assert_ok();
    served.assert_header_contains("content-disposition", "attachment");
}

/// Upload one in-memory file to `url`, as the UI's multipart form does.
///
/// `Accept: application/json` only picks the error rendering: the test app
/// has no Inertia root view, and the status code is what these tests assert.
async fn upload_file(
    fixture: &Fixture,
    url: &str,
    bytes: Vec<u8>,
    name: &str,
) -> laravel::testing::TestResponse {
    fixture
        .app
        .post(url)
        .header("Accept", "application/json")
        .form(serde_json::json!({}))
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(bytes, name),
        )
        .await
}

#[tokio::test]
async fn upload_enforces_the_field_accept_and_max_size() {
    let fixture = fixture(&["todos.manage"]).await;
    let pdf = b"%PDF-1.7\n%\xE2\xE3\xCF\xD3\n1 0 obj\n".to_vec();

    // accept: ".pdf" - a text file under another extension is refused.
    upload_file(
        &fixture,
        "/admin/upload?resource=todos&field=document",
        b"plain text".to_vec(),
        "note.txt",
    )
    .await
    .assert_status(415);

    // A real PDF satisfies the extension and the sniffed type.
    upload_file(
        &fixture,
        "/admin/upload?resource=todos&field=document",
        pdf.clone(),
        "report.pdf",
    )
    .await
    .assert_ok();

    // maxSize is kilobytes: a 2 KB file exceeds maxSize: 1.
    upload_file(
        &fixture,
        "/admin/upload?resource=todos&field=document",
        vec![0u8; 2048],
        "big.pdf",
    )
    .await
    .assert_status(413);

    // accept: "image/*" matches the sniffed content, not the file name.
    upload_file(
        &fixture,
        "/admin/upload?resource=todos&field=image",
        b"not an image".to_vec(),
        "photo.png",
    )
    .await
    .assert_status(415);

    // An unresolvable ?field= is a client error, never a silent fallback to
    // the global limits.
    upload_file(
        &fixture,
        "/admin/upload?resource=todos&field=missing",
        b"x".to_vec(),
        "a.txt",
    )
    .await
    .assert_status(400);

    // Without ?resource= the field cannot resolve either.
    upload_file(
        &fixture,
        "/admin/upload?field=document",
        b"x".to_vec(),
        "a.txt",
    )
    .await
    .assert_status(400);

    // No ?field= keeps the global upload behavior untouched.
    upload_file(
        &fixture,
        "/admin/upload?resource=todos",
        b"x".to_vec(),
        "a.txt",
    )
    .await
    .assert_ok();
}
