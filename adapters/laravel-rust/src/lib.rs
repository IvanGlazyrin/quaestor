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
//! `PUT|PATCH /admin/{resource}/{id}` and `DELETE /admin/{resource}/{id}`, and
//! shares `contractVersion`, `navigation`, `permissions`, `currentUrl` and
//! `adminUrl` with every page through [`HandleInertiaRequests`].
//!
//! Writes validate the submitted form against the resource's rule strings
//! (the shared subset in `spec/rule-vectors.md`, plus `unique`/`exists` on the
//! database), keep only whitelisted columns, answer `422` with an `errors`
//! object when validation fails, and redirect `303` to the list with a flash
//! message on success. `create`, `update` and `delete` are checked against the
//! resource's permission keys (`modelCreate`/`modelUpdate`/`modelDelete`,
//! falling back to `manage`).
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

pub mod form;
pub mod handlers;
pub mod middleware;
pub mod props;
pub mod query;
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

pub use form::{SaveMode, flatten_fields, writable_values};
pub use middleware::HandleInertiaRequests as InertiaMiddleware;
pub use props::{
    CONTRACT_VERSION, FormPageProps, ListPageProps, NavigationGroup, NavigationItem, navigation,
    permission_key,
};
pub use query::{
    DEFAULT_PER_PAGE, ListQuery, PaginatedRecords, apply, count_rows, find, is_sortable, paginate,
    searchable_fields,
};
pub use schema::{
    Column, FieldSchema, Filter, FormSchema, ListSchema, Navigation, Permissions, Resource,
    SchemaError, SchemaLoader, Sort, is_valid_identifier, validate_resource, walk_filters,
};
pub use validation::{Rule, parse_rules, validate_form, validate_value};

/// Everything the adapter needs at request time: the schema loader, the admin
/// base URL, the page-size cap and the granted permissions.
#[derive(Clone, Debug)]
pub struct Admin {
    loader: SchemaLoader,
    base_url: String,
    per_page_cap: u32,
    permissions: Arc<[String]>,
    asset_version: Option<String>,
}

impl Admin {
    /// Build an admin from an explicit schema loader, with defaults for the
    /// rest (`/admin`, a `500`-row cap, no permissions, the Vite manifest hash
    /// as asset version).
    #[must_use]
    pub fn new(loader: SchemaLoader) -> Self {
        Self {
            loader,
            base_url: DEFAULT_ADMIN_URL.to_owned(),
            per_page_cap: DEFAULT_PER_PAGE_CAP,
            permissions: Arc::from(Vec::new()),
            asset_version: None,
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

    /// Whether the granted permissions satisfy `action` on `resource`.
    ///
    /// A resource that declares no permission for the action is open; `*`
    /// grants everything.
    #[must_use]
    pub fn can(&self, action: &str, resource: &Resource) -> bool {
        match permission_key(resource, action) {
            None => true,
            Some(required) => self
                .permissions
                .iter()
                .any(|granted| granted == required || granted == "*"),
        }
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
            });
    }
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
