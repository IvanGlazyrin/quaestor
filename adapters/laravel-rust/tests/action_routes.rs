//! Integration tests for record actions
//! (`POST /admin/{resource}/{id}/actions/{handler}`) on a real Laravel
//! application with SQLite in memory.

mod common;

use std::sync::{Arc, Mutex};

use common::{exec, fixture, fixture_with};
use laravel::testing::MakesHttpRequests;
use quaestor_laravel_rust::{ActionContext, ActionError, ActionFlash, ActionResult};

const TODOS_YAML: &str = r#"
resource: todos
table: todos
label: Todos
permissions:
  manage: todos.manage
  modelUpdate: todos.update
  modelDelete: todos.delete
form:
  fields:
    title: { type: text }
"#;

async fn with_todos(permissions: &[&str]) -> common::Fixture {
    let fixture = fixture(&[("todos.yaml", TODOS_YAML)], permissions).await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (1, 'alpha'), (2, 'beta')",
    )
    .await;
    fixture
}

fn captured() -> Arc<Mutex<Option<ActionContext>>> {
    Arc::new(Mutex::new(None))
}

#[tokio::test]
async fn action_dispatches_the_registered_handler_with_its_context() {
    let slot = captured();
    let recorder = Arc::clone(&slot);
    let fixture = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        move |admin| {
            admin.action("todos", "onSave", move |context| {
                *recorder.lock().unwrap() = Some(context);
                Ok(ActionResult::new()
                    .data(
                        serde_json::json!({ "serial": "SN-9" })
                            .as_object()
                            .unwrap()
                            .clone(),
                    )
                    .redirect("/admin/todos")
                    .flash(ActionFlash::success("Saved")))
            })
        },
    )
    .await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (1, 'alpha')",
    )
    .await;

    let response = fixture
        .app
        .post("/admin/todos/1/actions/onSave")
        .json(serde_json::json!({ "serial": "SN-1", "force": true }))
        .await;
    response.assert_ok();

    let context = slot.lock().unwrap().take().expect("handler ran");
    assert_eq!(context.resource.resource, "todos");
    assert_eq!(context.id, "1");
    assert_eq!(context.data["serial"], "SN-1");
    assert_eq!(context.data["force"], true);
    assert_eq!(context.request.method, "POST");
    assert_eq!(context.request.path, "/admin/todos/1/actions/onSave");

    let body = response.json();
    assert_eq!(body["ok"], true);
    assert_eq!(body["handler"], "onSave");
    assert_eq!(body["data"]["serial"], "SN-9");
    assert_eq!(body["redirect"], "/admin/todos");
    assert_eq!(body["flash"]["type"], "success");
    assert_eq!(body["flash"]["message"], "Saved");
}

#[tokio::test]
async fn wildcard_fallback_loses_to_an_exact_registration() {
    let fixture = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        |admin| {
            admin
                .action("*", "onCheck", |_| {
                    Ok(ActionResult::new().data(
                        serde_json::json!({ "via": "wildcard" })
                            .as_object()
                            .unwrap()
                            .clone(),
                    ))
                })
                .action("todos", "onCheck", |_| {
                    Ok(ActionResult::new().data(
                        serde_json::json!({ "via": "exact" })
                            .as_object()
                            .unwrap()
                            .clone(),
                    ))
                })
        },
    )
    .await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (1, 'alpha')",
    )
    .await;

    let response = fixture
        .app
        .post("/admin/todos/1/actions/onCheck")
        .json(serde_json::json!({}))
        .await;
    response.assert_ok();
    assert_eq!(response.json()["data"]["via"], "exact");
}

#[tokio::test]
async fn unknown_handler_record_or_resource_is_404() {
    let fixture = with_todos(&["todos.manage", "todos.update"]).await;
    fixture
        .app
        .post("/admin/todos/1/actions/onMissing")
        .json(serde_json::json!({}))
        .await
        .assert_not_found();
    fixture
        .app
        .post("/admin/todos/999/actions/onSave")
        .json(serde_json::json!({}))
        .await
        .assert_not_found();
    fixture
        .app
        .post("/admin/todos/abc/actions/onSave")
        .json(serde_json::json!({}))
        .await
        .assert_not_found();
    fixture
        .app
        .post("/admin/missing/1/actions/onSave")
        .json(serde_json::json!({}))
        .await
        .assert_not_found();
}

#[tokio::test]
async fn body_errors_are_400_and_oversized_bodies_are_413() {
    let fixture = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        |admin| admin.action("todos", "onSave", |_| Ok(ActionResult::new())),
    )
    .await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (1, 'alpha')",
    )
    .await;

    // A JSON array is not an object body.
    let response = fixture
        .app
        .post("/admin/todos/1/actions/onSave")
        .json(serde_json::json!([1, 2]))
        .await;
    response.assert_status(400);
    assert_eq!(response.json()["ok"], false);
    assert!(
        response.json()["error"]
            .as_str()
            .is_some_and(|error| !error.is_empty()),
        "{}",
        response.json()
    );

    // Malformed JSON is rejected by the framework before the handler.
    fixture
        .app
        .post("/admin/todos/1/actions/onSave")
        .header("accept", "application/json")
        .body("{\"serial\": ")
        .header("content-type", "application/json")
        .await
        .assert_status(400);

    // Over the framework's body limit.
    let big = format!("{{\"x\":\"{}\"}}", "a".repeat(2 * 1024 * 1024 + 1));
    fixture
        .app
        .post("/admin/todos/1/actions/onSave")
        .header("accept", "application/json")
        .body(big)
        .header("content-type", "application/json")
        .await
        .assert_status(413);
}

#[tokio::test]
async fn action_requires_manage_and_model_update() {
    let register = |admin: quaestor_laravel_rust::Admin| {
        admin.action("todos", "onSave", |_| Ok(ActionResult::new()))
    };

    let denied_manage =
        fixture_with(&[("todos.yaml", TODOS_YAML)], &["todos.update"], register).await;
    exec(
        &denied_manage,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY)",
    )
    .await;
    exec(&denied_manage, "INSERT INTO todos (id) VALUES (1)").await;
    denied_manage
        .app
        .post("/admin/todos/1/actions/onSave")
        .json(serde_json::json!({}))
        .await
        .assert_forbidden();

    let denied_update =
        fixture_with(&[("todos.yaml", TODOS_YAML)], &["todos.manage"], register).await;
    exec(
        &denied_update,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY)",
    )
    .await;
    exec(&denied_update, "INSERT INTO todos (id) VALUES (1)").await;
    denied_update
        .app
        .post("/admin/todos/1/actions/onSave")
        .json(serde_json::json!({}))
        .await
        .assert_forbidden();

    let granted = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        register,
    )
    .await;
    exec(&granted, "CREATE TABLE todos (id INTEGER PRIMARY KEY)").await;
    exec(&granted, "INSERT INTO todos (id) VALUES (1)").await;
    granted
        .app
        .post("/admin/todos/1/actions/onSave")
        .json(serde_json::json!({}))
        .await
        .assert_ok();
}

#[tokio::test]
async fn action_permission_override_replaces_model_update() {
    let register = |admin: quaestor_laravel_rust::Admin| {
        admin
            .action("todos", "onDelete", |_| Ok(ActionResult::new()))
            .action_permission("todos", "onDelete", "modelDelete")
    };

    // manage + modelUpdate is not enough for a delete-like handler.
    let without_delete = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        register,
    )
    .await;
    exec(
        &without_delete,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY)",
    )
    .await;
    exec(&without_delete, "INSERT INTO todos (id) VALUES (1)").await;
    without_delete
        .app
        .post("/admin/todos/1/actions/onDelete")
        .json(serde_json::json!({}))
        .await
        .assert_forbidden();

    let with_delete = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.delete"],
        register,
    )
    .await;
    exec(&with_delete, "CREATE TABLE todos (id INTEGER PRIMARY KEY)").await;
    exec(&with_delete, "INSERT INTO todos (id) VALUES (1)").await;
    with_delete
        .app
        .post("/admin/todos/1/actions/onDelete")
        .json(serde_json::json!({}))
        .await
        .assert_ok();
}

#[tokio::test]
async fn handler_errors_and_panics_are_500_without_leaking_the_stack() {
    let fixture = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        |admin| {
            admin
                .action("todos", "onFail", |_| {
                    Err(ActionError::new("device offline"))
                })
                .action("todos", "onBoom", |_| panic!("boom"))
                .action("todos", "onFine", |_| Ok(ActionResult::new()))
        },
    )
    .await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (1, 'alpha')",
    )
    .await;

    let response = fixture
        .app
        .post("/admin/todos/1/actions/onFail")
        .json(serde_json::json!({}))
        .await;
    response.assert_status(500);
    assert_eq!(response.json()["ok"], false);

    let response = fixture
        .app
        .post("/admin/todos/1/actions/onBoom")
        .json(serde_json::json!({}))
        .await;
    response.assert_status(500);
    let error = response.json()["error"]
        .as_str()
        .unwrap_or_default()
        .to_owned();
    assert!(!error.contains('\n'), "no stack in the response: {error:?}");
    assert!(!error.contains("Backtrace"), "{error:?}");

    // The panic did not poison the endpoint or the process.
    fixture
        .app
        .post("/admin/todos/1/actions/onFine")
        .json(serde_json::json!({}))
        .await
        .assert_ok();
}

#[tokio::test]
async fn form_encoded_bodies_reach_the_handler_with_the_query_merged() {
    let slot = captured();
    let recorder = Arc::clone(&slot);
    let fixture = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        move |admin| {
            admin.action("todos", "onSave", move |context| {
                *recorder.lock().unwrap() = Some(context);
                Ok(ActionResult::new())
            })
        },
    )
    .await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (7, 'alpha')",
    )
    .await;

    fixture
        .app
        .post("/admin/todos/7/actions/onSave?from=query")
        .form(serde_json::json!({ "serial": "SN-1", "force": "true" }))
        .await
        .assert_ok();

    let context = slot.lock().unwrap().take().expect("handler ran");
    assert_eq!(context.data["serial"], "SN-1");
    assert_eq!(context.data["force"], "true");
    assert_eq!(context.data["from"], "query");
}

#[tokio::test]
async fn the_action_route_does_not_shadow_relation_routes() {
    let called = Arc::new(Mutex::new(false));
    let flag = Arc::clone(&called);
    let fixture = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        move |admin| {
            admin.action("*", "tags", move |_| {
                *flag.lock().unwrap() = true;
                Ok(ActionResult::new())
            })
        },
    )
    .await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (1, 'alpha')",
    )
    .await;

    // No `tags` relation is declared: the relation endpoints answer 404 and
    // never reach the same-named action.
    fixture
        .app
        .get("/admin/todos/1/tags")
        .header("x-inertia", "true")
        .await
        .assert_not_found();
    fixture
        .app
        .post("/admin/todos/1/tags")
        .json(serde_json::json!({}))
        .await
        .assert_not_found();
    assert!(!*called.lock().unwrap(), "relation routes ran the action");

    fixture
        .app
        .post("/admin/todos/1/actions/tags")
        .json(serde_json::json!({}))
        .await
        .assert_ok();
    assert!(*called.lock().unwrap());
}

#[tokio::test]
async fn the_action_route_is_post_only() {
    let called = Arc::new(Mutex::new(false));
    let flag = Arc::clone(&called);
    let fixture = fixture_with(
        &[("todos.yaml", TODOS_YAML)],
        &["todos.manage", "todos.update"],
        move |admin| {
            admin.action("todos", "onSave", move |_| {
                *flag.lock().unwrap() = true;
                Ok(ActionResult::new())
            })
        },
    )
    .await;
    exec(
        &fixture,
        "CREATE TABLE todos (id INTEGER PRIMARY KEY, title TEXT)",
    )
    .await;
    exec(
        &fixture,
        "INSERT INTO todos (id, title) VALUES (1, 'alpha')",
    )
    .await;

    let response = fixture
        .app
        .get("/admin/todos/1/actions/onSave")
        .header("x-inertia", "true")
        .await;
    assert!(
        response.status() == 404 || response.status() == 405,
        "GET action -> {}",
        response.status()
    );
    assert!(!*called.lock().unwrap(), "the hook ran on GET");
}
