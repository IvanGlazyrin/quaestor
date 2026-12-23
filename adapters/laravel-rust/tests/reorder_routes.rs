//! Integration tests for list reordering (`POST /admin/{resource}/reorder`)
//! on a real Laravel application with SQLite in memory.

mod common;

use common::{exec, fixture, order, scalar};
use laravel::testing::MakesHttpRequests;

const SHEDS_YAML: &str = r#"
resource: sheds
table: sheds
label: Sheds
permissions: { manage: sheds.manage, modelUpdate: sheds.update }
list:
  reorder: true
  columns:
    - { name: id, sortable: true }
    - { name: name }
    - { name: sort_order, type: number, sortable: true }
form:
  fields:
    name: { type: text }
"#;

async fn sheds(orders: &[i64]) -> common::Fixture {
    let fixture = fixture(
        &[("sheds.yaml", SHEDS_YAML)],
        &["sheds.manage", "sheds.update"],
    )
    .await;
    setup(&fixture, orders).await;
    fixture
}

async fn setup(fixture: &common::Fixture, orders: &[i64]) {
    exec(
        fixture,
        "CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, sort_order INTEGER)",
    )
    .await;
    exec(
        fixture,
        "CREATE TABLE other (id INTEGER PRIMARY KEY AUTOINCREMENT, sort_order INTEGER)",
    )
    .await;
    for sort_order in orders {
        exec(
            fixture,
            &format!("INSERT INTO sheds (name, sort_order) VALUES ('shed', {sort_order})"),
        )
        .await;
    }
    // id 42 exists in another table only: the sheds endpoint must not see it.
    exec(
        fixture,
        "INSERT INTO other (id, sort_order) VALUES (42, 99)",
    )
    .await;
}

async fn post(
    fixture: &common::Fixture,
    body: impl serde::Serialize,
) -> laravel::testing::TestResponse {
    fixture.app.post("/admin/sheds/reorder").json(body).await
}

#[tokio::test]
async fn ids_form_moves_records_and_answers_the_new_order() {
    let fixture = sheds(&[1, 2, 3]).await;

    let response = post(&fixture, serde_json::json!({ "ids": [3, 1, 2] })).await;
    response.assert_ok();
    assert_eq!(response.json()["ok"], true);
    assert_eq!(response.json()["ids"], serde_json::json!(["3", "1", "2"]));
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "3,1,2");

    // Moving down is the same operation with the swapped sequence.
    post(&fixture, serde_json::json!({ "ids": [1, 3, 2] }))
        .await
        .assert_ok();
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "1,3,2");

    // Repeating an applied order changes nothing.
    post(&fixture, serde_json::json!({ "ids": [1, 3, 2] }))
        .await
        .assert_ok();
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "1,3,2");
}

#[tokio::test]
async fn a_subset_only_permutes_the_listed_values() {
    let fixture = sheds(&[1, 2, 3]).await;
    // Values of {3,1} are {1,3}: 3 -> 1, 1 -> 3, record 2 keeps 2.
    post(&fixture, serde_json::json!({ "ids": [3, 1] }))
        .await
        .assert_ok();
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "3,2,1");
}

#[tokio::test]
async fn equal_sort_values_still_move() {
    let fixture = sheds(&[0, 0, 0]).await;
    post(&fixture, serde_json::json!({ "ids": [2, 1] }))
        .await
        .assert_ok();
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "2,1,3");
}

#[tokio::test]
async fn position_form_moves_one_record_to_an_absolute_rank() {
    let fixture = sheds(&[1, 2, 3]).await;

    let response = post(&fixture, serde_json::json!({ "id": 3, "position": 1 })).await;
    response.assert_ok();
    assert_eq!(response.json()["ids"], serde_json::json!(["3", "1", "2"]));
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "3,1,2");

    post(&fixture, serde_json::json!({ "id": 1, "position": 4 }))
        .await
        .assert_status(400);
    post(&fixture, serde_json::json!({ "id": 999, "position": 1 }))
        .await
        .assert_not_found();
    post(&fixture, serde_json::json!({ "id": 1, "position": "x" }))
        .await
        .assert_status(400);
}

#[tokio::test]
async fn october_wire_form_writes_the_posted_values() {
    let fixture = sheds(&[1, 2, 3]).await;

    post(
        &fixture,
        serde_json::json!({ "record_ids": [3, 2, 1], "sort_orders": [10, 20, 30] }),
    )
    .await
    .assert_ok();
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "3,2,1");
    assert_eq!(
        scalar(
            &fixture,
            "SELECT CAST(sort_order AS TEXT) FROM sheds WHERE id = 1"
        )
        .await,
        Some("30".to_owned())
    );

    // jQuery form posts send the values as strings; they are accepted too.
    post(
        &fixture,
        serde_json::json!({ "record_ids": ["1"], "sort_orders": ["7"] }),
    )
    .await
    .assert_ok();
    assert_eq!(
        scalar(
            &fixture,
            "SELECT CAST(sort_order AS TEXT) FROM sheds WHERE id = 1"
        )
        .await,
        Some("7".to_owned())
    );

    post(
        &fixture,
        serde_json::json!({ "record_ids": [1, 2], "sort_orders": [1] }),
    )
    .await
    .assert_status(400);
}

#[tokio::test]
async fn invalid_requests_write_nothing() {
    let fixture = sheds(&[1, 2, 3]).await;
    let cases: &[(&str, &str, u16)] = &[
        ("unknown id", r#"{"ids":[1,999]}"#, 404),
        ("id from another table", r#"{"ids":[42]}"#, 404),
        ("duplicate ids", r#"{"ids":[1,1]}"#, 400),
        ("empty ids", r#"{"ids":[]}"#, 400),
        ("missing form", r#"{}"#, 400),
        (
            "non-numeric sort order",
            r#"{"record_ids":[1],"sort_orders":["x"]}"#,
            400,
        ),
        ("bool id", r#"{"ids":[true]}"#, 400),
        ("fractional id", r#"{"ids":[1.5]}"#, 400),
        ("object id", r#"{"ids":[{"id":1}]}"#, 400),
        ("bool position id", r#"{"id":true,"position":1}"#, 400),
    ];
    for (name, body, status) in cases {
        fixture
            .app
            .post("/admin/sheds/reorder")
            .body(*body)
            .header("content-type", "application/json")
            .await
            .assert_status(*status);
        assert_eq!(
            order(&fixture, "sheds", "sort_order").await,
            "1,2,3",
            "{name}"
        );
    }

    // Malformed JSON is rejected by the framework.
    fixture
        .app
        .post("/admin/sheds/reorder")
        .header("accept", "application/json")
        .body(r#"{"ids":"#)
        .header("content-type", "application/json")
        .await
        .assert_status(400);
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "1,2,3");
}

#[tokio::test]
async fn form_encoded_bodies_are_accepted() {
    let fixture = sheds(&[1, 2, 3]).await;
    fixture
        .app
        .post("/admin/sheds/reorder")
        .body("ids[]=3&ids[]=1&ids[]=2")
        .header("content-type", "application/x-www-form-urlencoded")
        .await
        .assert_ok();
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "3,1,2");
}

#[tokio::test]
async fn a_mid_way_write_failure_rolls_the_reorder_back() {
    let fixture = sheds(&[1, 2, 3]).await;
    exec(
        &fixture,
        "CREATE TRIGGER fail_second BEFORE UPDATE ON sheds WHEN NEW.id = 2
         BEGIN SELECT RAISE(ABORT, 'boom'); END",
    )
    .await;

    post(&fixture, serde_json::json!({ "ids": [3, 1, 2] }))
        .await
        .assert_status(500);
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "1,2,3");
}

#[tokio::test]
async fn a_resource_without_reorder_answers_400() {
    let yaml = SHEDS_YAML.replace("  reorder: true\n", "");
    let fixture = fixture(&[("sheds.yaml", &yaml)], &["sheds.manage", "sheds.update"]).await;
    setup(&fixture, &[1, 2, 3]).await;
    post(&fixture, serde_json::json!({ "ids": [1] }))
        .await
        .assert_status(400);
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "1,2,3");
}

#[tokio::test]
async fn reorder_requires_manage_and_model_update() {
    let denied_manage = fixture(&[("sheds.yaml", SHEDS_YAML)], &["sheds.update"]).await;
    setup(&denied_manage, &[1, 2, 3]).await;
    post(&denied_manage, serde_json::json!({ "ids": [2, 1, 3] }))
        .await
        .assert_forbidden();

    let denied_update = fixture(&[("sheds.yaml", SHEDS_YAML)], &["sheds.manage"]).await;
    setup(&denied_update, &[1, 2, 3]).await;
    post(&denied_update, serde_json::json!({ "ids": [2, 1, 3] }))
        .await
        .assert_forbidden();
    assert_eq!(order(&denied_update, "sheds", "sort_order").await, "1,2,3");
}

#[tokio::test]
async fn an_inertia_request_is_redirected_back_with_a_flash() {
    let fixture = sheds(&[1, 2, 3]).await;
    let response = fixture
        .app
        .post("/admin/sheds/reorder")
        .header("x-inertia", "true")
        .json(serde_json::json!({ "ids": [2, 1, 3] }))
        .await;
    response.assert_status(303);
    response.assert_redirect_to("/admin/sheds");
    assert_eq!(order(&fixture, "sheds", "sort_order").await, "2,1,3");

    let page = fixture
        .app
        .get("/admin/sheds")
        .header("x-inertia", "true")
        .with_cookies_from(&response)
        .await;
    page.assert_ok();
    assert_eq!(page.json()["flash"]["success"], "Порядок сохранён.");
}

#[tokio::test]
async fn reorder_column_is_configurable() {
    let yaml = SHEDS_YAML.replace(
        "  reorder: true",
        "  reorder: true\n  reorderColumn: position",
    );
    let fixture = fixture(&[("sheds.yaml", &yaml)], &["sheds.manage", "sheds.update"]).await;
    exec(
        &fixture,
        "CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, sort_order INTEGER, position INTEGER)",
    )
    .await;
    for id in 1..=3 {
        exec(
            &fixture,
            &format!("INSERT INTO sheds (id, name, sort_order, position) VALUES ({id}, 'shed', {id}, {})", id * 10),
        )
        .await;
    }

    post(&fixture, serde_json::json!({ "ids": [3, 1, 2] }))
        .await
        .assert_ok();
    assert_eq!(order(&fixture, "sheds", "position").await, "3,1,2");
}

#[tokio::test]
async fn a_missing_reorder_column_fails_cleanly() {
    let yaml = SHEDS_YAML.replace(
        "  reorder: true",
        "  reorder: true\n  reorderColumn: position",
    );
    let fixture = fixture(&[("sheds.yaml", &yaml)], &["sheds.manage", "sheds.update"]).await;
    setup(&fixture, &[1, 2, 3]).await;

    let response = post(&fixture, serde_json::json!({ "ids": [1, 2] })).await;
    response.assert_status(500);
    assert!(
        response.json()["error"]
            .as_str()
            .unwrap_or_default()
            .contains("does not exist"),
        "{}",
        response.json()
    );
}
