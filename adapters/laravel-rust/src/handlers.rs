//! HTTP handlers for the admin resource pages.

use std::sync::Arc;

use laravel::db;
use laravel::http::Request;
use laravel::inertia::{self, Page};

use crate::Admin;
use crate::middleware::schema_error;
use crate::props::{FormPageProps, ListPageProps};
use crate::query::{ListQuery, find, paginate};
use crate::schema::Resource;

/// Look one resource up by its URL key, or answer `404`.
pub(crate) fn resource(admin: &Admin, name: &str) -> laravel::Result<Resource> {
    let resources = admin
        .loader()
        .load()
        .map_err(|error| schema_error(&error))?;
    resources
        .iter()
        .find(|resource| resource.resource == name)
        .cloned()
        .ok_or_else(|| laravel::abort(404))
}

/// `GET /admin/{resource}`: the list page.
pub(crate) async fn index(
    admin: Arc<Admin>,
    name: String,
    request: Request,
) -> laravel::Result<Page> {
    let resource = resource(&admin, &name)?;
    let connection = db::default_connection()?;
    let query = ListQuery::parse(
        request.uri().query().unwrap_or_default(),
        &resource,
        admin.per_page_cap(),
    );
    let records = paginate(&connection, &resource, &query).await?;

    let props = ListPageProps {
        can_manage: admin.can("manage", &resource),
        can_view: admin.can("view", &resource),
        base_url: admin.resource_url(&resource),
        resource,
        records,
        query,
    };
    Ok(inertia::render("ResourceIndex", props))
}

/// `GET /admin/{resource}/create` and `GET /admin/{resource}/{id}/edit`: the
/// form page. `id` selects edit mode.
pub(crate) async fn form(
    admin: Arc<Admin>,
    name: String,
    id: Option<String>,
) -> laravel::Result<Page> {
    let resource = resource(&admin, &name)?;
    let base_url = admin.resource_url(&resource);

    let (record, mode, submit_url, method) = match id {
        None => (None, "create", base_url.clone(), "post"),
        Some(raw) => {
            let id: i64 = raw.parse().map_err(|_| laravel::abort(404))?;
            let connection = db::default_connection()?;
            let record = find(&connection, &resource, id)
                .await?
                .ok_or_else(|| laravel::abort(404))?;
            (Some(record), "edit", format!("{base_url}/{id}"), "put")
        }
    };

    let props = FormPageProps {
        can_manage: admin.can("manage", &resource),
        can_create: admin.can("create", &resource),
        can_update: admin.can("update", &resource),
        resource,
        record,
        mode: mode.to_owned(),
        submit_url,
        method: method.to_owned(),
        base_url,
    };
    Ok(inertia::render("ResourceForm", props))
}
