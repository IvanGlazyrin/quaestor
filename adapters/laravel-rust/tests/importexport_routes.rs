//! Integration tests for CSV import/export
//! (`GET /admin/{resource}/export`, `POST /admin/{resource}/import`) on a real
//! Laravel application with SQLite in memory.

mod common;

use common::{exec, fixture};
use laravel::testing::MakesHttpRequests;

const POSTS_YAML: &str = r#"
resource: posts
table: posts
label: Posts
permissions:
  view: posts.view
  manage: posts.manage
  modelCreate: posts.create
list:
  exportable: true
  importable: true
  searchable: [title]
  columns:
    - { name: id, sortable: true }
    - { name: title, sortable: true }
    - { name: secret, invisible: true }
    - { name: body }
form:
  fields:
    title: { type: text, rules: "max:10" }
    body: { type: textarea }
    slug: { type: text, readonly: true }
"#;

const ALL_PERMISSIONS: &[&str] = &["posts.view", "posts.manage", "posts.create"];

async fn posts() -> common::Fixture {
    let fixture = fixture(&[("posts.yaml", POSTS_YAML)], ALL_PERMISSIONS).await;
    exec(
        &fixture,
        "CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT, secret TEXT, body TEXT, slug TEXT)",
    )
    .await;
    for (id, title, secret, body) in [
        (1, "Первый", "s1", "one"),
        (2, "Second", "s2", "two"),
        (3, "=SUM(A1:A2)", "s3", "three"),
    ] {
        exec(
            &fixture,
            &format!(
                "INSERT INTO posts (id, title, secret, body) VALUES ({id}, '{title}', '{secret}', '{body}')"
            ),
        )
        .await;
    }
    fixture
}

#[tokio::test]
async fn export_streams_the_list_selection_as_csv_with_a_bom() {
    let fixture = posts().await;
    let response = fixture
        .app
        .get("/admin/posts/export?search=Перв&sort=title&dir=asc")
        .await;
    response.assert_ok();

    let content_type = response
        .header("content-type")
        .unwrap_or_default()
        .to_owned();
    assert!(content_type.starts_with("text/csv"), "{content_type}");
    let disposition = response
        .header("content-disposition")
        .unwrap_or_default()
        .to_owned();
    assert!(disposition.contains("attachment"), "{disposition}");
    assert!(disposition.contains(".csv"), "{disposition}");

    let body = response.text();
    assert!(
        body.starts_with('\u{FEFF}'),
        "CSV starts with a BOM: {body:?}"
    );
    let body = body.trim_start_matches('\u{FEFF}');
    let lines: Vec<&str> = body.trim_end().split('\n').collect();
    assert_eq!(lines[0], "id,title,body", "invisible columns are skipped");
    assert_eq!(lines.len(), 2, "the search selects one record: {lines:?}");
    assert_eq!(lines[1], "1,Первый,one");
}

#[tokio::test]
async fn export_neutralizes_spreadsheet_formulas() {
    let fixture = posts().await;
    let response = fixture.app.get("/admin/posts/export?sort=id&dir=asc").await;
    response.assert_ok();
    let body = response.text();
    assert!(body.contains("'=SUM(A1:A2)"), "formula neutralized: {body}");
    assert!(!body.contains("\n3,=SUM"), "no raw formula: {body}");
}

#[tokio::test]
async fn export_requires_opt_in_and_view_permission() {
    let yaml = POSTS_YAML.replace("  exportable: true\n", "");
    let fixture = fixture(&[("posts.yaml", &yaml)], ALL_PERMISSIONS).await;
    fixture
        .app
        .get("/admin/posts/export")
        .header("accept", "application/json")
        .await
        .assert_not_found();

    let denied = fixture_exportable_without_view().await;
    denied
        .app
        .get("/admin/posts/export")
        .header("accept", "application/json")
        .await
        .assert_forbidden();
}

async fn fixture_exportable_without_view() -> common::Fixture {
    fixture(&[("posts.yaml", POSTS_YAML)], &["posts.manage"]).await
}

#[tokio::test]
async fn import_creates_rows_skips_empty_and_ignores_unknown_columns() {
    let fixture = posts().await;
    let csv = "title,body,unknown\nНовый,Текст,x\n\n,,\n";
    let response = fixture
        .app
        .post("/admin/posts/import")
        .attach(
            "file",
            laravel::http::client::Attachment::from_data(csv.as_bytes().to_vec(), "rows.csv"),
        )
        .await;
    response.assert_ok();
    let result = response.json();
    assert_eq!(result["imported"], 1);
    assert_eq!(result["skipped"], 1);
    assert!(result.get("errors").is_none(), "{result}");

    let count = scalar_count(&fixture, "SELECT COUNT(*) FROM posts WHERE title = 'Новый'").await;
    assert_eq!(count, 1);
}

#[tokio::test]
async fn import_accepts_a_raw_csv_body() {
    let fixture = posts().await;
    let response = fixture
        .app
        .post("/admin/posts/import")
        .body("title\nRaw\n")
        .header("content-type", "text/csv")
        .await;
    response.assert_ok();
    assert_eq!(response.json()["imported"], 1);
    assert_eq!(
        scalar_count(&fixture, "SELECT COUNT(*) FROM posts WHERE title = 'Raw'").await,
        1
    );
}

#[tokio::test]
async fn import_requires_opt_in_and_model_create() {
    let yaml = POSTS_YAML.replace("  importable: true\n", "");
    let not_importable = fixture(&[("posts.yaml", &yaml)], ALL_PERMISSIONS).await;
    not_importable
        .app
        .post("/admin/posts/import")
        .header("accept", "application/json")
        .body("title\nX\n")
        .header("content-type", "text/csv")
        .await
        .assert_not_found();

    let denied = fixture(&[("posts.yaml", POSTS_YAML)], &["posts.manage"]).await;
    denied
        .app
        .post("/admin/posts/import")
        .header("accept", "application/json")
        .body("title\nX\n")
        .header("content-type", "text/csv")
        .await
        .assert_forbidden();
}

#[tokio::test]
async fn import_rejects_a_header_without_importable_columns_and_an_empty_body() {
    let fixture = posts().await;
    let response = fixture
        .app
        .post("/admin/posts/import")
        .body("unknown,other\n1,2\n")
        .header("content-type", "text/csv")
        .await;
    response.assert_status(400);
    assert!(
        response.json()["errors"][0]
            .as_str()
            .unwrap_or_default()
            .contains("no importable columns"),
        "{}",
        response.json()
    );

    fixture
        .app
        .post("/admin/posts/import")
        .body("")
        .header("content-type", "text/csv")
        .await
        .assert_status(400);
}

#[tokio::test]
async fn import_reports_validation_failures_per_row() {
    let fixture = posts().await;
    let response = fixture
        .app
        .post("/admin/posts/import")
        .body("title,body\nway-too-long-slug,ok\nfine,fine\n")
        .header("content-type", "text/csv")
        .await;
    response.assert_ok();
    let result = response.json();
    assert_eq!(result["imported"], 1);
    assert_eq!(result["skipped"], 1);
    let errors = result["errors"].as_array().expect("errors");
    assert_eq!(errors.len(), 1);
    assert!(errors[0].as_str().unwrap().contains("title"), "{result}");
}

#[tokio::test]
async fn import_skips_rows_with_nothing_to_insert() {
    let yaml = r#"
resource: posts
table: posts
label: Posts
list:
  importable: true
  columns: [{ name: title }]
form:
  fields:
    title: { type: text }
    later: { type: text, updateOnly: true }
"#;
    let fixture = fixture(&[("posts.yaml", yaml)], &[]).await;
    exec(
        &fixture,
        "CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT, later TEXT)",
    )
    .await;
    // `later` is importable (a data column) but not writable on create.
    let response = fixture
        .app
        .post("/admin/posts/import")
        .body("later\nx\n")
        .header("content-type", "text/csv")
        .await;
    response.assert_ok();
    let result = response.json();
    assert_eq!(result["imported"], 0);
    assert_eq!(result["skipped"], 1);
    assert!(
        result["errors"][0]
            .as_str()
            .unwrap()
            .contains("nothing to insert"),
        "{result}"
    );
}

#[tokio::test]
async fn import_reads_tab_and_secondary_tab_fields() {
    let yaml = r#"
resource: posts
table: posts
label: Posts
list:
  importable: true
  columns: [{ name: title }]
form:
  tabs:
    Main:
      title: { type: text, rules: "required" }
      subtitle: { type: text }
  secondaryTabs:
    Extra:
      body: { type: textarea }
"#;
    let fixture = fixture(&[("posts.yaml", yaml)], &[]).await;
    exec(
        &fixture,
        "CREATE TABLE posts (id INTEGER PRIMARY KEY, title TEXT, subtitle TEXT, body TEXT)",
    )
    .await;
    let response = fixture
        .app
        .post("/admin/posts/import")
        .body("title,subtitle,body\nЗаголовок,Подзаголовок,Текст\n")
        .header("content-type", "text/csv")
        .await;
    response.assert_ok();
    assert_eq!(response.json()["imported"], 1);
    let row = fixture
        .app
        .get("/admin/posts?perPage=1")
        .header("x-inertia", "true")
        .await;
    row.assert_ok();
    let record = &row.json()["props"]["records"]["data"][0];
    assert_eq!(record["title"], "Заголовок");
    assert_eq!(record["subtitle"], "Подзаголовок");
    assert_eq!(record["body"], "Текст");
}

#[tokio::test]
async fn import_rejects_an_oversized_raw_body() {
    let fixture = posts().await;
    let big = "title\n".to_owned() + &"a".repeat(2 * 1024 * 1024);
    fixture
        .app
        .post("/admin/posts/import")
        .header("accept", "application/json")
        .body(big)
        .header("content-type", "text/csv")
        .await
        .assert_status(413);
}

/// The first column of the first row as an integer.
async fn scalar_count(fixture: &common::Fixture, sql: &str) -> i64 {
    let row = common::connection(fixture)
        .await
        .query(laravel::db::AssertSqlSafe(sql.to_owned()))
        .select_one()
        .await
        .expect("query")
        .expect("one row");
    row.try_get::<Option<i64>>(0).expect("decode").unwrap_or(0)
}
