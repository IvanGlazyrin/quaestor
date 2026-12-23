//! Laravel Rust adapter for Quaestor.
//!
//! Implements the adapter side of `spec/inertia-contract.ts`: it loads
//! `admin/resources/*.yaml` schemas, lists, filters, creates, updates and
//! deletes records through Laravel's query builder, and renders Inertia
//! `ResourceIndex` / `ResourceForm` pages on a Laravel [`Router`].
//!
//! # Wiring
//!
//! Register the admin routes in a route file and let the adapter attach its
//! Inertia middleware:
//!
//! ```no_run
//! use laravel::prelude::*;
//! use quaestor_laravel_rust::Admin;
//!
//! fn web(route: &mut Router) {
//!     // Reads QUAESTOR_RESOURCE_PATH, QUAESTOR_DEV, QUAESTOR_ADMIN_URL...
//!     Admin::from_env().routes(route);
//! }
//! ```
//!
//! Or build the configuration in code and keep it for tests:
//!
//! ```no_run
//! use laravel::prelude::*;
//! use quaestor_laravel_rust::{Admin, SchemaLoader};
//!
//! fn web(route: &mut Router) {
//!     let admin = Admin::new(SchemaLoader::new("admin/resources", true))
//!         .with_base_url("/admin")
//!         .with_per_page_cap(100)
//!         .with_permissions(["todos.view", "todos.manage"]);
//!     admin.routes(route);
//! }
//! ```
//!
//! The adapter registers `GET /admin/{resource}`, `GET /admin/{resource}/create`,
//! `GET /admin/{resource}/{id}/edit`, `POST /admin/{resource}`,
//! `PUT|PATCH /admin/{resource}/{id}`, `DELETE /admin/{resource}/{id}`,
//! `POST /admin/{resource}/bulk-delete`, the relation manager endpoints
//! (`GET|POST /admin/{resource}/{id}/{relation}` and
//! `PUT|DELETE /admin/{resource}/{id}/{relation}/{relatedId}`),
//! `POST /admin/upload` and `GET /_quaestor/uploads/{file}`, and shares
//! `contractVersion`, `navigation`, `permissions`, `currentUrl` and `adminUrl`
//! with every page through [`HandleInertiaRequests`].
//!
//! In dev mode (the schema loader's dev flag, `QUAESTOR_DEV` / `APP_DEBUG`) it
//! also registers the dev-only Builder page (`GET /admin/builder`) and its API
//! (`/admin/builder/tables|introspect|diff|migration|table|apply|resource|permissions|model`,
//! see [`builder`]): database introspection, schema diff, migration SQL
//! generation and YAML resource persistence. Executing DDL requires a loopback
//! client or the `builder.apply` permission.
//!
//! Every route enforces the resource's permission keys: reads require `view`
//! and `modelView`, the create page and store require `manage` and
//! `modelCreate`, edit and update `manage` and `modelUpdate`, delete and bulk
//! delete `manage` and `modelDelete`. A declared key that is not granted
//! answers `403`; undeclared keys are open, and `*` grants everything.
//!
//! Relation managers follow a form field's `relationManager:` schema (see
//! [`relation`]): `attached`/`available` reads for `belongsToMany`,
//! `morphToMany`, `hasMany`, `hasOne`, `morphMany`, `belongsTo` and `morphTo`,
//! pivot `attach`/`detach`/`update`/`sync`, owner-link attach/detach for
//! `belongsTo`/`morphTo`, and creating/updating/deleting related records.
//! Relation-manager fields submitted with the main form are synced after the
//! parent row in the same transaction. Reading the relation requires
//! `manage`; each mutation also requires the `model*` permission of its
//! action, as in the Go adapter. The form page preloads the `relationManagers`
//! prop of every declared manager on edit.
//!
//! Writes validate the submitted form against the resource's rule strings
//! (the shared subset in `spec/rule-vectors.md`, plus `unique`/`exists` on the
//! database), including the child fields of `nestedform`/`repeater` widgets,
//! keep only whitelisted columns, answer `422` with an `errors` object when
//! validation fails, and redirect `303` to the list with a flash message on
//! success. On create the schema `default` of read-only fields is applied
//! server-side: HTTP values for them are never trusted.
//!
//! Uploads go through the framework's file storage (`laravel::storage`):
//! `POST /admin/upload` stores one multipart file on the configured disk (a
//! client-submitted `disk` is ignored), enforces the `accept`/`maxSize` of the
//! schema field named by `?resource=&field=` (`415`/`413`), and answers
//! `{url, path, name, size, disk}`; the file is served back by
//! `GET /_quaestor/uploads/{file}`, which enforces the same permission scope
//! as the upload (configured `upload_permission`, else `?resource=` manage,
//! else public) and forces active content types to download.
//!
//! # Configuration
//!
//! | Variable | Meaning | Default |
//! | --- | --- | --- |
//! | `QUAESTOR_RESOURCE_PATH` | YAML resource directory | `admin/resources` |
//! | `QUAESTOR_DEV` / `APP_DEBUG` | Re-scan schemas on every access | off |
//! | `QUAESTOR_ADMIN_URL` | Admin base URL | `/admin` |
//! | `QUAESTOR_PER_PAGE_CAP` | Maximum `perPage` | `500` |
//! | `QUAESTOR_PERMISSIONS` | Comma-separated granted permission keys | none |
//! | `QUAESTOR_ASSET_VERSION` | Inertia asset version override | Vite manifest hash |
//! | `QUAESTOR_UPLOAD_DISK` | Storage disk for uploads | default disk |
//! | `QUAESTOR_UPLOAD_DIR` | Directory on that disk | `uploads` |
//! | `QUAESTOR_UPLOAD_URL` | URL uploads are served from | `/_quaestor/uploads` |
//! | `QUAESTOR_UPLOAD_PERMISSION` | Permission for unscoped uploads | none |

pub mod builder;
pub mod form;
pub mod handlers;
pub mod middleware;
pub mod props;
pub mod query;
pub mod relation;
pub mod schema;
pub mod validation;

use std::path::PathBuf;
use std::sync::Arc;

use laravel::http::Request;
use laravel::inertia;
use laravel::routing::{Params, Router};

use crate::middleware::HandleInertiaRequests;
use crate::props::DEFAULT_ADMIN_URL;
use crate::query::DEFAULT_PER_PAGE_CAP;

pub use form::{SaveMode, flatten_fields, readable_record, writable_values};
pub use middleware::HandleInertiaRequests as InertiaMiddleware;
pub use props::{
    CONTRACT_VERSION, FormPageProps, ListPageProps, NavigationGroup, NavigationItem,
    model_permission_key, navigation, permission_key,
};
pub use query::{
    DEFAULT_PER_PAGE, ListQuery, PaginatedRecords, apply, count_rows, find, is_sortable, paginate,
    searchable_fields,
};
pub use relation::{
    DEFAULT_RELATION_LIMIT, MAX_RELATION_LIMIT, RelationContext, RelationData, RelationManager,
    SelectOption, parse_relation_page,
};
pub use schema::{
    Column, FieldSchema, Filter, FormSchema, ListSchema, Navigation, Permissions, Resource,
    SchemaError, SchemaLoader, Sort, is_valid_identifier, validate_resource, walk_filters,
};
pub use validation::{Rule, parse_rules, validate_form, validate_value};

/// Everything the adapter needs at request time: the schema loader, the admin
/// base URL, the page-size cap, the granted permissions and the upload
/// configuration.
#[derive(Clone, Debug)]
pub struct Admin {
    loader: SchemaLoader,
    base_url: String,
    per_page_cap: u32,
    permissions: Arc<[String]>,
    asset_version: Option<String>,
    upload_disk: Option<String>,
    upload_dir: String,
    upload_url: String,
    upload_permission: Option<String>,
}

/// Default URL uploaded files are served from, matching the Go adapter.
pub const DEFAULT_UPLOAD_URL: &str = "/_quaestor/uploads";
/// Default directory (on the upload disk) stored files go to.
pub const DEFAULT_UPLOAD_DIR: &str = "uploads";

impl Admin {
    /// Build an admin from an explicit schema loader, with defaults for the
    /// rest (`/admin`, a `500`-row cap, no permissions, the Vite manifest hash
    /// as asset version, the default disk for uploads).
    #[must_use]
    pub fn new(loader: SchemaLoader) -> Self {
        Self {
            loader,
            base_url: DEFAULT_ADMIN_URL.to_owned(),
            per_page_cap: DEFAULT_PER_PAGE_CAP,
            permissions: Arc::from(Vec::new()),
            asset_version: None,
            upload_disk: None,
            upload_dir: DEFAULT_UPLOAD_DIR.to_owned(),
            upload_url: DEFAULT_UPLOAD_URL.to_owned(),
            upload_permission: None,
        }
    }

    /// Build an admin from the environment, as the crate docs describe.
    #[must_use]
    pub fn from_env() -> Self {
        let mut admin = Self::new(SchemaLoader::from_env());
        if let Ok(url) = std::env::var("QUAESTOR_ADMIN_URL") {
            admin.base_url = url;
        }
        if let Some(cap) = std::env::var("QUAESTOR_PER_PAGE_CAP")
            .ok()
            .and_then(|cap| cap.parse().ok())
        {
            admin.per_page_cap = cap;
        }
        if let Ok(permissions) = std::env::var("QUAESTOR_PERMISSIONS") {
            admin.permissions = permissions
                .split(',')
                .map(str::trim)
                .filter(|permission| !permission.is_empty())
                .map(str::to_owned)
                .collect::<Vec<_>>()
                .into();
        }
        if let Ok(version) = std::env::var("QUAESTOR_ASSET_VERSION") {
            admin.asset_version = Some(version);
        }
        if let Ok(disk) = std::env::var("QUAESTOR_UPLOAD_DISK") {
            admin.upload_disk = Some(disk);
        }
        if let Ok(dir) = std::env::var("QUAESTOR_UPLOAD_DIR") {
            admin.upload_dir = dir;
        }
        if let Ok(url) = std::env::var("QUAESTOR_UPLOAD_URL") {
            admin.upload_url = url;
        }
        if let Ok(permission) = std::env::var("QUAESTOR_UPLOAD_PERMISSION") {
            admin.upload_permission = Some(permission);
        }
        admin
    }

    /// The schema loader shared by the routes and the Inertia middleware.
    #[must_use]
    pub fn loader(&self) -> &SchemaLoader {
        &self.loader
    }

    /// The admin base URL, without a trailing slash.
    #[must_use]
    pub fn base_url(&self) -> &str {
        self.base_url.trim_end_matches('/')
    }

    /// The maximum page size a list request may ask for.
    #[must_use]
    pub fn per_page_cap(&self) -> u32 {
        self.per_page_cap
    }

    /// The permission keys granted to the current user.
    #[must_use]
    pub fn permissions(&self) -> &[String] {
        &self.permissions
    }

    /// The configured Inertia asset version, if any. `None` lets Laravel hash
    /// the Vite build manifest.
    #[must_use]
    pub fn asset_version(&self) -> Option<&str> {
        self.asset_version.as_deref()
    }

    /// The URL of one resource's list page.
    #[must_use]
    pub fn resource_url(&self, resource: &Resource) -> String {
        format!("{}/{}", self.base_url(), resource.resource)
    }

    /// Whether the granted permissions include `key`; `*` grants every key.
    #[must_use]
    pub fn has_permission(&self, key: &str) -> bool {
        self.permissions
            .iter()
            .any(|granted| granted == key || granted == "*")
    }

    /// Whether the granted permissions satisfy `action` on `resource`.
    ///
    /// A resource that declares no permission for the action is open; `*`
    /// grants everything. `create`/`update`/`delete` fall back to `manage`
    /// when no `model*` permission is declared.
    #[must_use]
    pub fn can(&self, action: &str, resource: &Resource) -> bool {
        match permission_key(resource, action) {
            None => true,
            Some(required) => self.has_permission(required),
        }
    }

    /// Whether the granted permissions satisfy the October-style `model*`
    /// permission for `action` (`modelView`, `modelCreate`, ...).
    ///
    /// A resource that declares no `model*` permission for the action is open.
    #[must_use]
    pub fn can_model(&self, action: &str, resource: &Resource) -> bool {
        match model_permission_key(resource, action) {
            None => true,
            Some(required) => self.has_permission(required),
        }
    }

    /// Whether the user may view the resource: `view` and `modelView`.
    #[must_use]
    pub fn can_view(&self, resource: &Resource) -> bool {
        self.can("view", resource) && self.can_model("view", resource)
    }

    /// Whether the user may create records: `manage` and `modelCreate`.
    #[must_use]
    pub fn can_create(&self, resource: &Resource) -> bool {
        self.can("manage", resource) && self.can_model("create", resource)
    }

    /// Whether the user may update records: `manage` and `modelUpdate`.
    #[must_use]
    pub fn can_update(&self, resource: &Resource) -> bool {
        self.can("manage", resource) && self.can_model("update", resource)
    }

    /// Whether the user may delete records: `manage` and `modelDelete`.
    #[must_use]
    pub fn can_delete(&self, resource: &Resource) -> bool {
        self.can("manage", resource) && self.can_model("delete", resource)
    }

    /// The disk uploads are stored on; `None` uses the application's default
    /// disk.
    #[must_use]
    pub fn upload_disk(&self) -> Option<&str> {
        self.upload_disk.as_deref()
    }

    /// The directory (on the upload disk) stored files go to.
    #[must_use]
    pub fn upload_dir(&self) -> &str {
        self.upload_dir.trim_matches('/')
    }

    /// The URL uploaded files are served from, without a trailing slash.
    #[must_use]
    pub fn upload_url(&self) -> &str {
        self.upload_url.trim_end_matches('/')
    }

    /// The permission required to upload without a `?resource=` scope, if any.
    #[must_use]
    pub fn upload_permission(&self) -> Option<&str> {
        self.upload_permission.as_deref()
    }

    /// Set the admin base URL (`/admin` by default).
    #[must_use]
    pub fn with_base_url(mut self, url: impl Into<String>) -> Self {
        self.base_url = url.into();
        self
    }

    /// Set the maximum page size.
    #[must_use]
    pub fn with_per_page_cap(mut self, cap: u32) -> Self {
        self.per_page_cap = cap;
        self
    }

    /// Set the granted permission keys.
    #[must_use]
    pub fn with_permissions(
        mut self,
        permissions: impl IntoIterator<Item = impl Into<String>>,
    ) -> Self {
        self.permissions = permissions
            .into_iter()
            .map(Into::into)
            .collect::<Vec<_>>()
            .into();
        self
    }

    /// Override the Inertia asset version.
    #[must_use]
    pub fn with_asset_version(mut self, version: impl Into<String>) -> Self {
        self.asset_version = Some(version.into());
        self
    }

    /// Store uploads on the named disk instead of the default one.
    #[must_use]
    pub fn with_upload_disk(mut self, disk: impl Into<String>) -> Self {
        self.upload_disk = Some(disk.into());
        self
    }

    /// Store uploads under `dir` on the upload disk (`uploads` by default).
    #[must_use]
    pub fn with_upload_dir(mut self, dir: impl Into<String>) -> Self {
        self.upload_dir = dir.into();
        self
    }

    /// Serve uploads under `url` (`/_quaestor/uploads` by default). Only a
    /// path starting with `/` gets a serving route.
    #[must_use]
    pub fn with_upload_url(mut self, url: impl Into<String>) -> Self {
        self.upload_url = url.into();
        self
    }

    /// Require `permission` for uploads that carry no `?resource=` scope.
    #[must_use]
    pub fn with_upload_permission(mut self, permission: impl Into<String>) -> Self {
        self.upload_permission = Some(permission.into());
        self
    }

    /// Register the admin routes and their Inertia middleware on `route`.
    ///
    /// Mount the route file in the `web` group so sessions and CSRF work.
    pub fn routes(&self, route: &mut Router) {
        let admin = Arc::new(self.clone());

        route
            .prefix(self.base_url())
            .middleware(middleware::middleware(Arc::clone(&admin)))
            .group(move |route| {
                let index_admin = Arc::clone(&admin);
                route.get(
                    "/{resource}",
                    move |Params(resource): Params<String>, request: Request| {
                        let admin = Arc::clone(&index_admin);
                        async move { handlers::index(admin, resource, request).await }
                    },
                );

                let create_admin = Arc::clone(&admin);
                route.get(
                    "/{resource}/create",
                    move |Params(resource): Params<String>| {
                        let admin = Arc::clone(&create_admin);
                        async move { handlers::form(admin, resource, None).await }
                    },
                );

                let edit_admin = Arc::clone(&admin);
                route.get(
                    "/{resource}/{id}/edit",
                    move |Params((resource, id)): Params<(String, String)>| {
                        let admin = Arc::clone(&edit_admin);
                        async move { handlers::form(admin, resource, Some(id)).await }
                    },
                );

                let store_admin = Arc::clone(&admin);
                route.post(
                    "/{resource}",
                    move |Params(resource): Params<String>, request: Request| {
                        let admin = Arc::clone(&store_admin);
                        async move { handlers::store(admin, resource, request).await }
                    },
                );

                let put_admin = Arc::clone(&admin);
                route.put(
                    "/{resource}/{id}",
                    move |Params((resource, id)): Params<(String, String)>, request: Request| {
                        let admin = Arc::clone(&put_admin);
                        async move { handlers::update(admin, resource, id, request).await }
                    },
                );

                let patch_admin = Arc::clone(&admin);
                route.patch(
                    "/{resource}/{id}",
                    move |Params((resource, id)): Params<(String, String)>, request: Request| {
                        let admin = Arc::clone(&patch_admin);
                        async move { handlers::update(admin, resource, id, request).await }
                    },
                );

                let delete_admin = Arc::clone(&admin);
                route.delete(
                    "/{resource}/{id}",
                    move |Params((resource, id)): Params<(String, String)>| {
                        let admin = Arc::clone(&delete_admin);
                        async move { handlers::destroy(admin, resource, id).await }
                    },
                );

                let relation_index_admin = Arc::clone(&admin);
                route.get(
                    "/{resource}/{id}/{relation}",
                    move |Params((resource, id, relation)): Params<(String, String, String)>,
                          request: Request| {
                        let admin = Arc::clone(&relation_index_admin);
                        async move {
                            handlers::relation_index(admin, resource, id, relation, request).await
                        }
                    },
                );

                let relation_store_admin = Arc::clone(&admin);
                route.post(
                    "/{resource}/{id}/{relation}",
                    move |Params((resource, id, relation)): Params<(String, String, String)>,
                          request: Request| {
                        let admin = Arc::clone(&relation_store_admin);
                        async move {
                            handlers::relation_store(admin, resource, id, relation, request).await
                        }
                    },
                );

                let relation_update_admin = Arc::clone(&admin);
                route.put(
                    "/{resource}/{id}/{relation}/{relatedId}",
                    move |Params((resource, id, relation, related_id)): Params<(
                        String,
                        String,
                        String,
                        String,
                    )>,
                          request: Request| {
                        let admin = Arc::clone(&relation_update_admin);
                        async move {
                            handlers::relation_update(
                                admin, resource, id, relation, related_id, request,
                            )
                            .await
                        }
                    },
                );

                let relation_destroy_admin = Arc::clone(&admin);
                route.delete(
                    "/{resource}/{id}/{relation}/{relatedId}",
                    move |Params((resource, id, relation, related_id)): Params<(
                        String,
                        String,
                        String,
                        String,
                    )>| {
                        let admin = Arc::clone(&relation_destroy_admin);
                        async move {
                            handlers::relation_destroy(admin, resource, id, relation, related_id)
                                .await
                        }
                    },
                );

                let bulk_admin = Arc::clone(&admin);
                route.post(
                    "/{resource}/bulk-delete",
                    move |Params(resource): Params<String>, request: Request| {
                        let admin = Arc::clone(&bulk_admin);
                        async move { handlers::bulk_delete(admin, resource, request).await }
                    },
                );

                let upload_admin = Arc::clone(&admin);
                route.post("/upload", move |request: Request| {
                    let admin = Arc::clone(&upload_admin);
                    async move { handlers::upload(admin, request).await }
                });

                // Builder: dev only, like the Go adapter's
                // `RegisterBuilderRoutes`. Dev mode here is the schema
                // loader's dev flag (QUAESTOR_DEV / APP_DEBUG).
                if admin.loader().is_dev() {
                    register_builder_routes(route, &admin);
                }
            });

        // Uploaded files are served outside the admin prefix, as in the Go
        // adapter. An absolute upload URL (a CDN) is served elsewhere.
        let upload_url = self.upload_url().to_owned();
        if upload_url.starts_with('/') {
            let serve_admin = Arc::new(self.clone());
            route.get(
                &format!("{upload_url}/{{file}}"),
                move |Params(file): Params<String>, request: Request| {
                    let admin = Arc::clone(&serve_admin);
                    async move { handlers::serve_upload(admin, file, request).await }
                },
            );
        }
    }
}

/// Register the dev-only Builder page and API on the admin group.
///
/// The routes mirror the Go adapter's `RegisterBuilderRoutes`: the page and
/// every endpoint exist only in dev mode, and DDL execution (apply,
/// create-table with `apply`) additionally requires a loopback client or the
/// `builder.apply` permission.
fn register_builder_routes(route: &mut Router, admin: &Arc<Admin>) {
    let page_admin = Arc::clone(admin);
    route.get("/builder", move |request: Request| {
        let admin = Arc::clone(&page_admin);
        async move { builder::page(admin, request).await }
    });

    let tables_admin = Arc::clone(admin);
    route.get("/builder/tables", move |request: Request| {
        let admin = Arc::clone(&tables_admin);
        async move { builder::tables_endpoint(admin, request).await }
    });

    let introspect_admin = Arc::clone(admin);
    route.post("/builder/introspect", move |request: Request| {
        let admin = Arc::clone(&introspect_admin);
        async move { builder::introspect_endpoint(admin, request).await }
    });

    let diff_admin = Arc::clone(admin);
    route.post("/builder/diff", move |request: Request| {
        let admin = Arc::clone(&diff_admin);
        async move { builder::diff_endpoint(admin, request).await }
    });

    let migration_admin = Arc::clone(admin);
    route.post("/builder/migration", move |request: Request| {
        let admin = Arc::clone(&migration_admin);
        async move { builder::migration_endpoint(admin, request).await }
    });

    let table_admin = Arc::clone(admin);
    route.post("/builder/table", move |request: Request| {
        let admin = Arc::clone(&table_admin);
        async move { builder::create_table_endpoint(admin, request).await }
    });

    let apply_admin = Arc::clone(admin);
    route.post("/builder/apply", move |request: Request| {
        let admin = Arc::clone(&apply_admin);
        async move { builder::apply_endpoint(admin, request).await }
    });

    let resource_admin = Arc::clone(admin);
    route.post("/builder/resource", move |request: Request| {
        let admin = Arc::clone(&resource_admin);
        async move { builder::save_resource_endpoint(admin, request).await }
    });

    let permissions_admin = Arc::clone(admin);
    route.post("/builder/permissions", move |request: Request| {
        let admin = Arc::clone(&permissions_admin);
        async move { builder::permissions_endpoint(admin, request).await }
    });

    let model_admin = Arc::clone(admin);
    route.post("/builder/model", move |request: Request| {
        let admin = Arc::clone(&model_admin);
        async move { builder::model_endpoint(admin, request).await }
    });
}

/// Register the admin routes with the configuration from the environment.
///
/// Shorthand for [`Admin::routes`] on [`Admin::from_env`].
pub fn routes(route: &mut Router) {
    Admin::from_env().routes(route);
}

/// The Inertia middleware type this adapter registers.
///
/// Kept for callers that mount it themselves instead of using
/// [`Admin::routes`].
pub fn inertia_middleware(admin: Arc<Admin>) -> HandleInertiaRequests {
    HandleInertiaRequests::new(admin)
}

/// The directory an application stores resource schemas in by default.
#[must_use]
pub fn default_resource_path() -> PathBuf {
    PathBuf::from("admin/resources")
}

/// Re-export the framework's Inertia `Page`, so callers build one import path.
pub use inertia::Page;
