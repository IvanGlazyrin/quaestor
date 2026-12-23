//! `HandleInertiaRequests`: shares the contract version, navigation,
//! permissions and the asset version with every admin page.

use std::sync::Arc;

use laravel::http::Request;
use laravel::inertia::{self, Adapter, Props, props};

use crate::Admin;
use crate::props::{CONTRACT_VERSION, navigation};
use crate::schema::SchemaError;

/// Inertia middleware for the admin routes.
///
/// Mount it on the `web` group (or let [`Admin::routes`](crate::Admin::routes)
/// attach it to the admin group), and the UI receives the shared props it needs
/// to boot: `contractVersion`, `navigation`, `permissions`, `currentUrl` and
/// `adminUrl`.
#[derive(Clone, Debug)]
pub struct HandleInertiaRequests {
    admin: Arc<Admin>,
}

impl HandleInertiaRequests {
    /// Share props for the admin configuration in `admin`.
    #[must_use]
    pub fn new(admin: Arc<Admin>) -> Self {
        Self { admin }
    }
}

impl inertia::Middleware for HandleInertiaRequests {
    fn version(&self) -> Option<String> {
        self.admin.asset_version().map(str::to_owned)
    }

    async fn share(&self, request: &Request) -> laravel::Result<Props> {
        let resources = self
            .admin
            .loader()
            .load()
            .map_err(|error| schema_error(&error))?;

        Ok(props! {
            contractVersion => CONTRACT_VERSION,
            navigation => navigation(&resources, self.admin.base_url()),
            permissions => self.admin.permissions().to_vec(),
            currentUrl => request.path(),
            adminUrl => self.admin.base_url(),
        })
    }

    fn error_page(&self) -> Option<&str> {
        Some("Error")
    }
}

/// Adapt [`HandleInertiaRequests`] into group middleware.
pub fn middleware(admin: Arc<Admin>) -> Adapter<HandleInertiaRequests> {
    inertia::middleware(HandleInertiaRequests::new(admin))
}

/// Turn a schema error into a `500` response error.
pub(crate) fn schema_error(error: &SchemaError) -> laravel::Error {
    laravel::abort_with(500, error.to_string())
}
