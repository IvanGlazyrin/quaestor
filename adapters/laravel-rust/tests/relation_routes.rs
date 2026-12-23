//! Integration test: the relation-manager routes and the `relationManagers`
//! form props on a real Laravel application with a SQLite in-memory database.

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
permissions:
  view: todos.view
  manage: todos.manage
  modelCreate: todos.create
  modelUpdate: todos.update
  modelDelete: todos.delete
form:
  fields:
    title: { label: Title, type: text }
    tags:
      label: Tags
      type: relation
      relationManager:
        kind: belongsToMany
        resource: tags
        relatedTable: tags
        labelField: name
        valueField: id
        pivotTable: todo_tag
        pivotForeignKey: todo_id
        pivotRelatedKey: tag_id
        pivotFields:
          - { name: amount, type: number }
          - { name: note, type: text }
    profile:
      label: Profile
      type: relation
      relationManager:
        kind: hasOne
        relatedTable: profiles
        foreignKey: todo_id
        labelField: bio
    owner:
      label: Owner
      type: relation
      relationManager:
        kind: belongsTo
        relatedTable: owners
        foreignKey: owner_id
        labelField: name
    guarded:
      label: Guarded
      type: relation
      relationManager:
        kind: belongsToMany
        relatedTable: tags
        labelField: name
        valueField: id
        pivotTable: todo_tag
        pivotForeignKey: todo_id
        pivotRelatedKey: tag_id
        allowCreate: false
        allowDetach: false
"#;

const TAGS_YAML: &str = r#"
resource: tags
table: tags
label: Tags
list:
  columns:
    - { name: id }
    - { name: name }
form:
  fields:
    name: { label: Name, type: text }
"#;

const POSTS_YAML: &str = r#"
resource: posts
table: posts
label: Posts
modelClass: App\Post
form:
  fields:
    title: { label: Title, type: text }
    tags:
      label: Tags
      type: relation
      relationManager:
        kind: morphToMany
        relatedTable: tags
        labelField: name
        valueField: id
        pivotTable: taggables
        pivotForeignKey: taggable_id
        pivotRelatedKey: tag_id
        morphName: taggable
    comments:
      label: Comments
      type: relation
      relationManager:
        kind: morphMany
        relatedTable: comments
        foreignKey: commentable_id
        morphName: commentable
        labelField: body
"#;

const COMMENTS_YAML: &str = r#"
resource: comments
table: comments
label: Comments
form:
  fields:
    body: { label: Body, type: text }
    subject:
      label: Subject
      type: relation
      relationManager:
        kind: morphTo
        relatedTable: posts
        foreignKey: subject_id
        morphName: subject
        model: App\Post
        labelField: title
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
        "quaestor-rust-relations-{}-{}",
        std::process::id(),
        NEXT.fetch_add(1, Ordering::Relaxed)
    ));
    let _ = std::fs::remove_dir_all(&dir);
    std::fs::create_dir_all(&dir).expect("resource dir");
    std::fs::write(dir.join("todos.yaml"), TODOS_YAML).expect("todos.yaml");
    std::fs::write(dir.join("tags.yaml"), TAGS_YAML).expect("tags.yaml");
    std::fs::write(dir.join("posts.yaml"), POSTS_YAML).expect("posts.yaml");
    std::fs::write(dir.join("comments.yaml"), COMMENTS_YAML).expect("comments.yaml");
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
    for statement in [
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT, owner_id INTEGER)",
        "CREATE TABLE tags (id INTEGER PRIMARY KEY, name TEXT)",
        "CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, amount INTEGER, note TEXT, UNIQUE(todo_id, tag_id))",
        "CREATE TABLE profiles (id INTEGER PRIMARY KEY, todo_id INTEGER, bio TEXT)",
        "CREATE TABLE owners (id INTEGER PRIMARY KEY, name TEXT)",
        "CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT)",
        "CREATE TABLE comments (id INTEGER PRIMARY KEY, body TEXT, commentable_id INTEGER, commentable_type TEXT, subject_id INTEGER, subject_type TEXT)",
        "CREATE TABLE taggables (tag_id INTEGER, taggable_id INTEGER, taggable_type TEXT)",
        "INSERT INTO todos (id, title, owner_id) VALUES (1, 'alpha', 1), (2, 'beta', NULL)",
        "INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South'), (3, 'East')",
        "INSERT INTO todo_tag (todo_id, tag_id, amount) VALUES (1, 1, 5)",
        "INSERT INTO profiles (id, todo_id, bio) VALUES (1, 1, 'existing')",
        "INSERT INTO owners (id, name) VALUES (1, 'Ada'), (2, 'Grace')",
        "INSERT INTO posts (id, title) VALUES (1, 'First post'), (2, 'Second post')",
        "INSERT INTO comments (id, body, commentable_id, commentable_type, subject_id, subject_type) VALUES (1, 'on post', 1, 'App\\Post', 1, 'App\\Post'), (2, 'on other', 1, 'App\\Comment', NULL, NULL)",
        "INSERT INTO taggables (tag_id, taggable_id, taggable_type) VALUES (1, 1, 'App\\Post'), (2, 1, 'App\\Comment')",
    ] {
        connection
            .query(laravel::db::AssertSqlSafe(statement.to_owned()))
            .statement()
            .await
            .expect(statement);
    }

    Fixture { app, dir }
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

async fn scalar(fixture: &Fixture, sql: &str) -> Option<i64> {
    db_row(fixture, sql)
        .await
        .try_get::<Option<i64>>(0)
        .unwrap()
}

#[tokio::test]
async fn relation_index_lists_attached_with_pivot_and_available() {
    let fixture = fixture(&["todos.manage"]).await;
    let response = fixture.app.get("/admin/todos/1/tags").await;
    response.assert_ok();
    let data = response.json();

    let attached = data["attached"].as_array().expect("attached array");
    assert_eq!(attached.len(), 1);
    assert_eq!(attached[0]["name"], "North");
    assert_eq!(attached[0]["_pivot"]["amount"], 5);
    assert!(
        attached[0].get("__pivot_amount").is_none(),
        "internal pivot aliases never leak: {}",
        attached[0]
    );

    let available: Vec<&str> = data["available"]
        .as_array()
        .expect("available array")
        .iter()
        .map(|option| option["label"].as_str().expect("label"))
        .collect();
    assert_eq!(available, vec!["East", "South"], "attached row is excluded");
    assert_eq!(data["available"][0]["value"], 3);
}

#[tokio::test]
async fn relation_index_pages_searches_and_caps() {
    let fixture = fixture(&["todos.manage"]).await;
    let manager = fixture.app.resolve::<DatabaseManager>().await;
    let connection = manager.default_connection().expect("default connection");
    for id in 10..=214 {
        connection
            .query("INSERT INTO tags (id, name) VALUES (?, ?)")
            .bind(id)
            .bind(format!("tag-{id:03}"))
            .insert()
            .await
            .expect("insert tag");
    }

    let available = |response: &laravel::testing::TestResponse| {
        response.json()["available"]
            .as_array()
            .expect("available")
            .len()
    };

    let response = fixture.app.get("/admin/todos/1/tags").await;
    response.assert_ok();
    assert_eq!(available(&response), 50, "default relation limit");

    let response = fixture.app.get("/admin/todos/1/tags?perPage=10000").await;
    response.assert_ok();
    assert_eq!(available(&response), 200, "perPage is capped at 200");

    let response = fixture
        .app
        .get("/admin/todos/1/tags?perPage=5&page=2")
        .await;
    response.assert_ok();
    let data = response.json();
    assert_eq!(data["available"].as_array().unwrap().len(), 5);
    assert_eq!(data["available"][0]["label"], "tag-013");

    let response = fixture.app.get("/admin/todos/1/tags?q=tag-02").await;
    response.assert_ok();
    assert_eq!(
        available(&response),
        10,
        "search matches the label substring"
    );
}

#[tokio::test]
async fn relation_search_folds_case_and_matches_literally() {
    let fixture = fixture(&["todos.manage"]).await;
    let manager = fixture.app.resolve::<DatabaseManager>().await;
    let connection = manager.default_connection().expect("default connection");
    for (id, name) in [
        (10, "Alpha_One"),
        (11, "AlphaXOne"),
        (12, "50% off"),
        (13, "north pole"),
    ] {
        connection
            .query("INSERT INTO tags (id, name) VALUES (?, ?)")
            .bind(id)
            .bind(name)
            .insert()
            .await
            .expect("insert tag");
    }

    let labels = |response: &laravel::testing::TestResponse| -> Vec<String> {
        response.json()["available"]
            .as_array()
            .expect("available")
            .iter()
            .map(|option| option["label"].as_str().expect("label").to_owned())
            .collect()
    };

    // The term is case-folded against the column, as in Go: "NORTH" matches
    // the stored "north pole".
    let response = fixture.app.get("/admin/todos/1/tags?q=NORTH").await;
    response.assert_ok();
    assert_eq!(labels(&response), ["north pole"]);

    // `_` in the term is literal, not the LIKE single-character wildcard:
    // "Alpha_One" must not match "AlphaXOne".
    let response = fixture.app.get("/admin/todos/1/tags?q=Alpha_One").await;
    response.assert_ok();
    assert_eq!(
        labels(&response),
        ["Alpha_One"],
        "`_` must not match any character"
    );

    // `%` is literal too (URL-encoded as %25), not the LIKE wildcard.
    let response = fixture.app.get("/admin/todos/1/tags?q=%25").await;
    response.assert_ok();
    assert_eq!(
        labels(&response),
        ["50% off"],
        "`%` must not match anything"
    );
}

#[tokio::test]
async fn relation_attach_updates_pivot_and_detach_removes_it() {
    let fixture = fixture(&[
        "todos.manage",
        "todos.create",
        "todos.update",
        "todos.delete",
    ])
    .await;

    let response = fixture
        .app
        .post("/admin/todos/1/tags")
        .json(serde_json::json!({ "attach": ["2"], "pivot": { "amount": 9, "note": "x" } }))
        .await;
    response.assert_ok();
    let row = db_row(
        &fixture,
        "SELECT amount, note FROM todo_tag WHERE todo_id = 1 AND tag_id = 2",
    )
    .await;
    assert_eq!(row.try_get::<Option<i64>>("amount").unwrap(), Some(9));
    assert_eq!(
        row.try_get::<Option<String>>("note").unwrap(),
        Some("x".to_owned())
    );
    let payload = response.json();
    let attached: Vec<&str> = payload["attached"]
        .as_array()
        .unwrap()
        .iter()
        .map(|record| record["name"].as_str().unwrap())
        .collect();
    assert!(attached.contains(&"South"));

    let response = fixture.app.delete("/admin/todos/1/tags/2").await;
    response.assert_ok();
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id = 2"
        )
        .await,
        Some(0)
    );
}

#[tokio::test]
async fn relation_put_updates_only_the_submitted_pivot_columns() {
    let fixture = fixture(&["todos.manage", "todos.update"]).await;
    fixture
        .app
        .put("/admin/todos/1/tags/1")
        .json(serde_json::json!({ "pivot": { "amount": 42 } }))
        .await
        .assert_ok();

    let row = db_row(
        &fixture,
        "SELECT amount, note FROM todo_tag WHERE todo_id = 1 AND tag_id = 1",
    )
    .await;
    assert_eq!(row.try_get::<Option<i64>>("amount").unwrap(), Some(42));
    assert_eq!(
        row.try_get::<Option<String>>("note").unwrap(),
        None,
        "an absent pivot column is never overwritten"
    );
}

#[tokio::test]
async fn relation_attach_is_transactional() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    // Tag 1 is already attached: the unique pivot constraint fails on it and
    // the whole attach must roll back.
    fixture
        .app
        .post("/admin/todos/1/tags")
        .json(serde_json::json!({ "attach": ["2", "3", "1"] }))
        .await
        .assert_status(400);
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id IN (2, 3)"
        )
        .await,
        Some(0),
        "partial attach rows must not stay"
    );
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id = 1"
        )
        .await,
        Some(1)
    );

    fixture
        .app
        .post("/admin/todos/1/tags")
        .json(serde_json::json!({ "attach": ["2", "3"] }))
        .await
        .assert_ok();
    assert_eq!(
        scalar(&fixture, "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1").await,
        Some(3)
    );
}

#[tokio::test]
async fn relation_routes_enforce_manage_and_model_permissions() {
    let no_manage = fixture(&[]).await;
    no_manage
        .app
        .get("/admin/todos/1/tags")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();

    let manage_only = fixture(&["todos.manage"]).await;
    manage_only.app.get("/admin/todos/1/tags").await.assert_ok();
    manage_only
        .app
        .post("/admin/todos/1/tags")
        .header("X-Inertia", "true")
        .json(serde_json::json!({ "attach": ["2"] }))
        .await
        .assert_forbidden();
    manage_only
        .app
        .put("/admin/todos/1/tags/1")
        .header("X-Inertia", "true")
        .json(serde_json::json!({ "pivot": { "amount": 1 } }))
        .await
        .assert_forbidden();
    manage_only
        .app
        .delete("/admin/todos/1/tags/1")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();
}

#[tokio::test]
async fn relation_unknown_names_are_not_found() {
    let fixture = fixture(&["todos.manage"]).await;
    fixture
        .app
        .get("/admin/todos/1/nope")
        .header("X-Inertia", "true")
        .await
        .assert_not_found();
    fixture
        .app
        .get("/admin/nope/1/tags")
        .header("X-Inertia", "true")
        .await
        .assert_not_found();
}

#[tokio::test]
async fn relation_has_one_and_belongs_to_read_and_write_the_owner_link() {
    let fixture = fixture(&["todos.manage", "todos.create", "todos.delete"]).await;

    let response = fixture.app.get("/admin/todos/1/profile").await;
    response.assert_ok();
    assert_eq!(response.json()["attached"][0]["bio"], "existing");
    assert_eq!(response.json()["available"], serde_json::json!([]));

    let response = fixture.app.get("/admin/todos/1/owner").await;
    response.assert_ok();
    assert_eq!(response.json()["attached"][0]["name"], "Ada");

    fixture
        .app
        .post("/admin/todos/1/owner")
        .json(serde_json::json!({ "attach": ["2"] }))
        .await
        .assert_ok();
    assert_eq!(
        scalar(&fixture, "SELECT owner_id FROM todos WHERE id = 1").await,
        Some(2)
    );

    fixture
        .app
        .delete("/admin/todos/1/owner/2")
        .await
        .assert_ok();
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todos WHERE id = 1 AND owner_id IS NULL"
        )
        .await,
        Some(1),
        "the owner link is cleared"
    );
    assert_eq!(
        scalar(&fixture, "SELECT COUNT(*) FROM owners WHERE id = 2").await,
        Some(0),
        "deleting a belongsTo related record also removes the row (Go semantics)"
    );
}

#[tokio::test]
async fn edit_form_preloads_relation_manager_props() {
    let fixture = fixture(&["todos.view", "todos.manage", "todos.update"]).await;
    let response = fixture
        .app
        .get("/admin/todos/1/edit")
        .header("X-Inertia", "true")
        .await;
    response.assert_ok();
    let props = &response.json()["props"];

    assert_eq!(
        props["relationManagers"]["tags"]["attached"][0]["name"],
        "North"
    );
    assert_eq!(
        props["relationManagers"]["tags"]["attached"][0]["_pivot"]["amount"],
        5
    );
    assert!(props["relationManagers"]["tags"]["available"].is_array());
    assert_eq!(
        props["relationManagers"]["profile"]["attached"][0]["bio"],
        "existing"
    );

    // The relation routes do not shadow the edit page.
    assert_eq!(response.json()["component"], "ResourceForm");
}

#[tokio::test]
async fn relation_morph_kinds_scope_by_type() {
    let fixture = fixture(&["posts.manage", "comments.manage", "comments.create"]).await;

    // morphToMany: only the pivot rows of this owner type are attached, and a
    // row attached to another type stays available.
    let response = fixture.app.get("/admin/posts/1/tags").await;
    response.assert_ok();
    let data = response.json();
    assert_eq!(data["attached"][0]["name"], "North");
    let available: Vec<&str> = data["available"]
        .as_array()
        .unwrap()
        .iter()
        .map(|option| option["label"].as_str().unwrap())
        .collect();
    assert_eq!(available, vec!["East", "South"]);

    // morphMany: children of another morph type are not listed.
    let response = fixture.app.get("/admin/posts/1/comments").await;
    response.assert_ok();
    let payload = response.json();
    let bodies: Vec<&str> = payload["attached"]
        .as_array()
        .unwrap()
        .iter()
        .map(|record| record["body"].as_str().unwrap())
        .collect();
    assert_eq!(bodies, vec!["on post"]);

    // morphTo: the owner's pair resolves the related row...
    let response = fixture.app.get("/admin/comments/1/subject").await;
    response.assert_ok();
    assert_eq!(response.json()["attached"][0]["title"], "First post");

    // ...and attaching rewrites both halves of the pair.
    fixture
        .app
        .post("/admin/comments/1/subject")
        .json(serde_json::json!({ "attach": ["2"] }))
        .await
        .assert_ok();
    let row = db_row(
        &fixture,
        "SELECT subject_id, subject_type FROM comments WHERE id = 1",
    )
    .await;
    assert_eq!(row.try_get::<Option<i64>>("subject_id").unwrap(), Some(2));
    assert_eq!(
        row.try_get::<Option<String>>("subject_type").unwrap(),
        Some("App\\Post".to_owned())
    );
}

#[tokio::test]
async fn relation_writes_respect_manager_flags() {
    let fixture = fixture(&[
        "todos.manage",
        "todos.create",
        "todos.update",
        "todos.delete",
    ])
    .await;

    // allowCreate: false refuses the create payload with 403 (as in Go)...
    fixture
        .app
        .post("/admin/todos/1/guarded")
        .json(serde_json::json!({ "data": { "name": "x" } }))
        .await
        .assert_forbidden();
    // ...and allowDetach: false refuses the detach even with modelDelete.
    fixture
        .app
        .delete("/admin/todos/1/guarded/1")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id = 1"
        )
        .await,
        Some(1),
        "the refused detach kept the pivot row"
    );
}

#[tokio::test]
async fn form_store_syncs_pivot_children_and_owner_link() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    fixture
        .app
        .post("/admin/todos")
        .json(serde_json::json!({
            "title": "fresh",
            "tags": [{ "id": "1", "amount": 9 }, "2"],
            "owner": "2",
            "profile": { "bio": "fresh bio" },
        }))
        .await
        .assert_status(303);

    let id = scalar(&fixture, "SELECT MAX(id) FROM todos")
        .await
        .expect("the new todo id");
    assert_eq!(
        scalar(
            &fixture,
            &format!("SELECT COUNT(*) FROM todo_tag WHERE todo_id = {id}")
        )
        .await,
        Some(2),
        "both pivot rows are attached"
    );
    assert_eq!(
        scalar(
            &fixture,
            &format!("SELECT amount FROM todo_tag WHERE todo_id = {id} AND tag_id = 1")
        )
        .await,
        Some(9),
        "the pivot payload is stored"
    );
    assert_eq!(
        scalar(
            &fixture,
            &format!("SELECT owner_id FROM todos WHERE id = {id}")
        )
        .await,
        Some(2),
        "belongsTo points the owner FK at the chosen id"
    );
    assert_eq!(
        scalar(
            &fixture,
            &format!("SELECT COUNT(*) FROM profiles WHERE todo_id = {id} AND bio = 'fresh bio'")
        )
        .await,
        Some(1),
        "hasOne creates the child bound to the owner"
    );
}

#[tokio::test]
async fn form_update_syncs_pivot_children_and_owner_link() {
    let fixture = fixture(&["todos.manage", "todos.update"]).await;
    fixture
        .app
        .put("/admin/todos/1")
        .json(serde_json::json!({
            "title": "alpha-2",
            "tags": ["3"],
            "owner": "2",
            "profile": { "id": "1", "bio": "renamed" },
        }))
        .await
        .assert_status(303);

    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id = 1"
        )
        .await,
        Some(0),
        "a pivot row missing from the payload is detached"
    );
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id = 3"
        )
        .await,
        Some(1),
        "a new pivot row is attached"
    );
    assert_eq!(
        scalar(&fixture, "SELECT owner_id FROM todos WHERE id = 1").await,
        Some(2)
    );
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM profiles WHERE id = 1 AND bio = 'renamed'"
        )
        .await,
        Some(1),
        "an existing hasOne child is updated"
    );
}

#[tokio::test]
async fn form_store_rolls_back_when_relation_sync_fails() {
    let fixture = fixture(&["todos.manage", "todos.create"]).await;
    fixture
        .app
        .post("/admin/todos")
        .json(serde_json::json!({
            "title": "rollback",
            // Profile 999 does not belong to the new owner: the hasOne
            // update is refused and the parent insert must roll back with it.
            "profile": { "id": "999", "bio": "ghost" },
        }))
        .await
        .assert_status(400);
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todos WHERE title = 'rollback'"
        )
        .await,
        Some(0),
        "the parent insert was rolled back"
    );
}

#[tokio::test]
async fn relation_store_creates_related_records() {
    let todos = fixture(&["todos.manage", "todos.create"]).await;
    todos
        .app
        .post("/admin/todos/1/tags")
        .json(serde_json::json!({ "data": { "name": "West" } }))
        .await
        .assert_ok();
    let tag = scalar(&todos, "SELECT id FROM tags WHERE name = 'West'")
        .await
        .expect("the created tag");
    assert_eq!(
        scalar(
            &todos,
            &format!("SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id = {tag}")
        )
        .await,
        Some(1),
        "the created row is attached"
    );

    // morphMany: the child is created with the owner's FK and morph type,
    // never the submitted ones.
    let posts = fixture(&[]).await;
    posts
        .app
        .post("/admin/posts/1/comments")
        .json(serde_json::json!({
            "data": { "body": "fresh comment", "commentable_id": 999, "commentable_type": "evil" },
        }))
        .await
        .assert_ok();
    assert_eq!(
        scalar(
            &posts,
            "SELECT COUNT(*) FROM comments WHERE body = 'fresh comment' AND commentable_id = 1 AND commentable_type = 'App\\Post'"
        )
        .await,
        Some(1)
    );

    // hasOne is singular: a second child is refused, a fresh owner gets one.
    todos
        .app
        .post("/admin/todos/1/profile")
        .json(serde_json::json!({ "data": { "bio": "second" } }))
        .await
        .assert_status(400);
    todos
        .app
        .post("/admin/todos/2/profile")
        .json(serde_json::json!({ "data": { "bio": "fresh" } }))
        .await
        .assert_ok();
    assert_eq!(
        scalar(
            &todos,
            "SELECT COUNT(*) FROM profiles WHERE todo_id = 2 AND bio = 'fresh'"
        )
        .await,
        Some(1)
    );

    // morphTo cannot create: its target type is the owner's existing pair.
    let comments = fixture(&[]).await;
    comments
        .app
        .post("/admin/comments/1/subject")
        .json(serde_json::json!({ "data": { "title": "x" } }))
        .await
        .assert_status(400);
}

#[tokio::test]
async fn relation_put_updates_the_related_record_and_the_pivot() {
    let fixture = fixture(&["todos.manage", "todos.update"]).await;
    fixture
        .app
        .put("/admin/todos/1/tags/1")
        .json(serde_json::json!({
            "pivot": { "amount": 11 },
            "data": { "name": "North renamed" },
        }))
        .await
        .assert_ok();

    let row = db_row(
        &fixture,
        "SELECT t.name, p.amount FROM tags t JOIN todo_tag p ON p.tag_id = t.id WHERE t.id = 1 AND p.todo_id = 1",
    )
    .await;
    assert_eq!(
        row.try_get::<Option<String>>("name").unwrap().as_deref(),
        Some("North renamed")
    );
    assert_eq!(row.try_get::<Option<i64>>("amount").unwrap(), Some(11));
}

#[tokio::test]
async fn relation_delete_removes_owned_children_and_only_detaches_pivots() {
    let fixture = fixture(&["todos.manage", "todos.delete"]).await;

    // hasOne child: the related row itself is deleted.
    fixture
        .app
        .delete("/admin/todos/1/profile/1")
        .await
        .assert_ok();
    assert_eq!(
        scalar(&fixture, "SELECT COUNT(*) FROM profiles WHERE id = 1").await,
        Some(0)
    );

    // Pivot: the pivot row goes, the related row stays.
    fixture
        .app
        .delete("/admin/todos/1/tags/1")
        .await
        .assert_ok();
    assert_eq!(
        scalar(
            &fixture,
            "SELECT COUNT(*) FROM todo_tag WHERE todo_id = 1 AND tag_id = 1"
        )
        .await,
        Some(0)
    );
    assert_eq!(
        scalar(&fixture, "SELECT COUNT(*) FROM tags WHERE id = 1").await,
        Some(1)
    );
}

#[tokio::test]
async fn relation_data_writes_refuse_foreign_rows() {
    let fixture = fixture(&["todos.manage", "todos.update", "todos.delete"]).await;

    // Profile 1 belongs to todo 1, not todo 2.
    fixture
        .app
        .put("/admin/todos/2/profile/1")
        .json(serde_json::json!({ "data": { "bio": "stolen" } }))
        .await
        .assert_status(400);
    fixture
        .app
        .delete("/admin/todos/2/profile/1")
        .header("X-Inertia", "true")
        .await
        .assert_status(400);
    assert_eq!(
        db_row(&fixture, "SELECT bio FROM profiles WHERE id = 1")
            .await
            .try_get::<Option<String>>("bio")
            .unwrap()
            .as_deref(),
        Some("existing"),
        "a foreign child is untouched"
    );

    // The owner's own child is updatable through the manager.
    fixture
        .app
        .put("/admin/todos/1/profile/1")
        .json(serde_json::json!({ "data": { "bio": "own" } }))
        .await
        .assert_ok();
    assert_eq!(
        db_row(&fixture, "SELECT bio FROM profiles WHERE id = 1")
            .await
            .try_get::<Option<String>>("bio")
            .unwrap()
            .as_deref(),
        Some("own")
    );
}

#[tokio::test]
async fn relation_data_writes_enforce_model_permissions() {
    let no_create = fixture(&["todos.manage"]).await;
    no_create
        .app
        .post("/admin/todos/1/tags")
        .header("X-Inertia", "true")
        .json(serde_json::json!({ "data": { "name": "denied" } }))
        .await
        .assert_forbidden();
    assert_eq!(
        scalar(
            &no_create,
            "SELECT COUNT(*) FROM tags WHERE name = 'denied'"
        )
        .await,
        Some(0),
        "the refused create wrote nothing"
    );

    let no_update = fixture(&["todos.manage", "todos.create"]).await;
    no_update
        .app
        .put("/admin/todos/1/tags/1")
        .header("X-Inertia", "true")
        .json(serde_json::json!({ "data": { "name": "denied" } }))
        .await
        .assert_forbidden();

    let no_delete = fixture(&["todos.manage", "todos.create", "todos.update"]).await;
    no_delete
        .app
        .delete("/admin/todos/1/profile/1")
        .header("X-Inertia", "true")
        .await
        .assert_forbidden();
}
