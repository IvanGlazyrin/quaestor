//! HTTP handlers for the admin resource pages and write endpoints.

use std::collections::BTreeMap;
use std::sync::Arc;

use laravel::db::{self, col};
use laravel::http::{Json, Redirect, Request, Response, StatusCode};
use laravel::inertia::{self, Page};
use serde_json::{Map, Value};

use crate::Admin;
use crate::form::{SaveMode, to_db_values, writable_values};
use crate::middleware::schema_error;
use crate::props::{FormPageProps, ListPageProps};
use crate::query::{ListQuery, find, paginate};
use crate::schema::Resource;
use crate::validation::validate_form;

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

/// Parse a route id, or answer `404` like the edit page does.
fn record_id(raw: &str) -> laravel::Result<i64> {
    raw.parse().map_err(|_| laravel::abort(404))
}

/// Enforce a permission action (`create`/`update`/`delete`), or answer `403`.
fn require_permission(admin: &Admin, action: &str, resource: &Resource) -> laravel::Result<()> {
    if admin.can(action, resource) {
        Ok(())
    } else {
        Err(laravel::abort(403))
    }
}

fn is_inertia(request: &Request) -> bool {
    request.header("x-inertia").is_some()
}

/// The `422` validation response: `{errors}` with the first message per field
/// for Inertia requests and every message for everyone else, like the Go
/// adapter.
fn validation_error(request: &Request, errors: BTreeMap<String, Vec<String>>) -> Response {
    let errors = if is_inertia(request) {
        let flat: Map<String, Value> = errors
            .into_iter()
            .map(|(field, mut messages)| {
                (
                    field,
                    Value::String(messages.drain(..).next().unwrap_or_default()),
                )
            })
            .collect();
        Value::Object(flat)
    } else {
        serde_json::to_value(errors).unwrap_or_else(|_| Value::Object(Map::new()))
    };
    Response::new(Json(serde_json::json!({ "errors": errors })))
        .with_status(StatusCode::UNPROCESSABLE_ENTITY)
}

/// A `303 See Other` redirect back to the resource list, with a flash message.
///
/// The message goes through the framework's Inertia flash API
/// ([`laravel::inertia::flash`]), which stores it in the session under
/// `inertia.flash_data`; the next page render exposes it as its `flash` field.
fn flash_redirect(
    admin: &Admin,
    resource: &Resource,
    key: &str,
    fallback: &str,
) -> laravel::Result<Response> {
    let message = resource
        .extra
        .get("customMessages")
        .and_then(|messages| messages.get(key))
        .and_then(Value::as_str)
        .map_or_else(|| format!("{}: {fallback}.", resource.label), str::to_owned);
    laravel::inertia::flash("success", &message)?;
    Ok(Response::new(
        Redirect::to(admin.resource_url(resource)).status(303),
    ))
}

/// `POST /admin/{resource}`: validate, whitelist and insert a record.
pub(crate) async fn store(
    admin: Arc<Admin>,
    name: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require_permission(&admin, "create", &resource)?;

    let data: Map<String, Value> = request.parse()?;
    let connection = db::default_connection()?;
    let errors = validate_form(
        resource.form.as_ref(),
        &data,
        SaveMode::Create,
        None,
        Some(&connection),
    )
    .await?;
    if !errors.is_empty() {
        return Ok(validation_error(&request, errors));
    }

    let values = writable_values(&resource, &data);
    if !values.is_empty() {
        connection
            .table(resource.table.as_str())
            .insert(to_db_values(&values))
            .await?;
    }

    flash_redirect(&admin, &resource, "flashCreate", "создано")
}

/// `PUT|PATCH /admin/{resource}/{id}`: validate, whitelist and update a record.
pub(crate) async fn update(
    admin: Arc<Admin>,
    name: String,
    raw_id: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require_permission(&admin, "update", &resource)?;
    let id = record_id(&raw_id)?;

    let data: Map<String, Value> = request.parse()?;
    let connection = db::default_connection()?;
    let exists = connection
        .table(resource.table.as_str())
        .filter(col("id").eq(id))
        .exists()
        .await?;
    if !exists {
        return Err(laravel::abort(404));
    }

    let errors = validate_form(
        resource.form.as_ref(),
        &data,
        SaveMode::Update,
        Some(id),
        Some(&connection),
    )
    .await?;
    if !errors.is_empty() {
        return Ok(validation_error(&request, errors));
    }

    let values = writable_values(&resource, &data);
    if !values.is_empty() {
        connection
            .table(resource.table.as_str())
            .filter(col("id").eq(id))
            .update(to_db_values(&values))
            .await?;
    }

    flash_redirect(&admin, &resource, "flashUpdate", "сохранено")
}

/// `DELETE /admin/{resource}/{id}`: delete a record.
pub(crate) async fn destroy(
    admin: Arc<Admin>,
    name: String,
    raw_id: String,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require_permission(&admin, "delete", &resource)?;
    let id = record_id(&raw_id)?;

    let connection = db::default_connection()?;
    let deleted = connection
        .table(resource.table.as_str())
        .filter(col("id").eq(id))
        .delete()
        .await?;
    if deleted == 0 {
        return Err(laravel::abort(404));
    }

    flash_redirect(&admin, &resource, "flashDelete", "удалено")
}
