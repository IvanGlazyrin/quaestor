//! Shared fixture for the action/reorder/import-export route tests: a Laravel
//! application on SQLite in memory with the admin routes of a resource
//! directory.
#![allow(dead_code)]

use std::path::PathBuf;
use std::sync::atomic::{AtomicUsize, Ordering};

use laravel::Application;
use laravel::config::Env;
use laravel::config::database::ConnectionConfig;
use laravel::config::session::Driver;
use laravel::crypt::{Cipher, Encrypter};
use laravel::db::{Connection, DatabaseManager};
use quaestor_laravel_rust::{Admin, SchemaLoader};

pub struct Fixture {
    pub app: Application,
    dir: PathBuf,
}

impl Drop for Fixture {
    fn drop(&mut self) {
        let _ = std::fs::remove_dir_all(&self.dir);
    }
}

/// A fresh resource directory holding one YAML file per `(name, content)`.
pub fn resource_dir(files: &[(&str, &str)]) -> PathBuf {
    static NEXT: AtomicUsize = AtomicUsize::new(0);
    let dir = std::env::temp_dir().join(format!(
        "quaestor-rust-routes-{}-{}",
        std::process::id(),
        NEXT.fetch_add(1, Ordering::Relaxed)
    ));
    let _ = std::fs::remove_dir_all(&dir);
    std::fs::create_dir_all(&dir).expect("resource dir");
    for (name, content) in files {
        std::fs::write(dir.join(name), content).expect("resource file");
    }
    dir
}

/// Boot the admin routes over the given resource files with `permissions`
/// granted, after `configure` had its chance to register hooks.
pub async fn fixture_with(
    files: &[(&str, &str)],
    permissions: &[&str],
    configure: impl FnOnce(Admin) -> Admin,
) -> Fixture {
    let dir = resource_dir(files);
    let admin = configure(
        Admin::new(SchemaLoader::new(&dir, true)).with_permissions(permissions.iter().copied()),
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
        })
        .with_routing(move |routing, _| {
            routing.web(move |route| admin.routes(route));
        })
        .create();

    Fixture { app, dir }
}

/// [`fixture_with`] without any hook registration.
pub async fn fixture(files: &[(&str, &str)], permissions: &[&str]) -> Fixture {
    fixture_with(files, permissions, |admin| admin).await
}

/// The application's default database connection.
pub async fn connection(fixture: &Fixture) -> Connection {
    let manager = fixture.app.resolve::<DatabaseManager>().await;
    manager.default_connection().expect("default connection")
}

/// Run one SQL statement.
pub async fn exec(fixture: &Fixture, sql: &str) {
    connection(fixture)
        .await
        .query(laravel::db::AssertSqlSafe(sql.to_owned()))
        .statement()
        .await
        .expect("statement");
}

/// The first column of the first row, as text.
pub async fn scalar(fixture: &Fixture, sql: &str) -> Option<String> {
    let row = connection(fixture)
        .await
        .query(laravel::db::AssertSqlSafe(sql.to_owned()))
        .select_one()
        .await
        .expect("query")
        .expect("one row");
    row.try_get::<Option<String>>(0).expect("decode")
}

/// The ids of a table ordered by `column, id`, comma-joined.
pub async fn order(fixture: &Fixture, table: &str, column: &str) -> String {
    let rows = connection(fixture)
        .await
        .query(laravel::db::AssertSqlSafe(format!(
            "SELECT id FROM {table} ORDER BY {column}, id"
        )))
        .select()
        .await
        .expect("query");
    rows.iter()
        .map(|row| {
            row.try_get::<Option<i64>>(0)
                .expect("decode")
                .map(|id| id.to_string())
                .unwrap_or_default()
        })
        .collect::<Vec<_>>()
        .join(",")
}
