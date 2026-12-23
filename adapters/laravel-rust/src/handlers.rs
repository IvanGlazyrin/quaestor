//! HTTP handlers for the admin resource pages and write endpoints.

use std::collections::BTreeMap;
use std::sync::Arc;

use laravel::db::{self, col};
use laravel::http::{IntoResponse, Json, Redirect, Request, Response, StatusCode, UploadedFile};
use laravel::inertia::{self, Page};
use laravel::storage;
use serde_json::{Map, Value};

use crate::Admin;
use crate::form::{
    SaveMode, find_upload_field, flatten_fields, nested_fields, readable_record, readonly_defaults,
    to_db_values, writable_values,
};
use crate::middleware::schema_error;
use crate::props::{FormPageProps, ListPageProps};
use crate::query::{ListQuery, find, paginate};
use crate::relation::{self, RelationContext, RelationData, RelationManager, parse_relation_page};
use crate::schema::{FieldSchema, FormSchema, Resource};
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
    require(&admin, |admin| admin.can_view(&resource))?;
    let connection = db::default_connection()?;
    let query = ListQuery::parse(
        request.uri().query().unwrap_or_default(),
        &resource,
        admin.per_page_cap(),
    );
    let records = paginate(&connection, &resource, &query).await?;

    let props = ListPageProps {
        can_manage: admin.can("manage", &resource),
        can_view: admin.can_view(&resource),
        can_create: admin.can_create(&resource),
        can_update: admin.can_update(&resource),
        can_delete: admin.can_delete(&resource),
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
    let editing = id.is_some();
    require(&admin, |admin| {
        if editing {
            admin.can_update(&resource)
        } else {
            admin.can_create(&resource)
        }
    })?;
    let base_url = admin.resource_url(&resource);

    let owner_id = id.clone();
    let (record, mode, submit_url, method) = match id {
        None => (None, "create", base_url.clone(), "post"),
        Some(raw) => {
            let id: i64 = raw.parse().map_err(|_| laravel::abort(404))?;
            let connection = db::default_connection()?;
            let record = find(&connection, &resource, id)
                .await?
                .ok_or_else(|| laravel::abort(404))?;
            (
                Some(readable_record(&resource, record)),
                "edit",
                format!("{base_url}/{id}"),
                "put",
            )
        }
    };

    let relation_managers = match &owner_id {
        Some(owner_id) => {
            let connection = db::default_connection()?;
            load_relation_managers(&admin, &resource, owner_id, &connection).await
        }
        None => BTreeMap::new(),
    };

    let props = FormPageProps {
        can_manage: admin.can("manage", &resource),
        can_create: !editing,
        can_update: editing,
        resource,
        record,
        mode: mode.to_owned(),
        submit_url,
        method: method.to_owned(),
        base_url,
        relation_managers,
    };
    Ok(inertia::render("ResourceForm", props))
}

/// Preload `relationManagers` props (attached + available) for every relation
/// field of a saved record, like the Go adapter's `loadRelationManagers`.
///
/// A failing manager degrades to an empty `{attached, available}` entry so the
/// form page still renders.
async fn load_relation_managers(
    admin: &Admin,
    resource: &Resource,
    owner_id: &str,
    connection: &laravel::db::Connection,
) -> BTreeMap<String, RelationData> {
    let mut out = BTreeMap::new();
    for (name, field) in flatten_fields(resource.form.as_ref()) {
        let Some(manager) = RelationManager::from_field(&field) else {
            continue;
        };
        let related = match manager.resource.as_deref() {
            Some(key) => admin.loader().get(key).ok().flatten(),
            None => None,
        };
        let context = RelationContext {
            manager,
            owner: resource.clone(),
            owner_id: owner_id.to_owned(),
            related,
            limit: 0,
            offset: 0,
            search: String::new(),
            all_rows: false,
        };
        let data = relation::relation_data(connection, &context)
            .await
            .unwrap_or_default();
        out.insert(name, data);
    }
    out
}

/// Parse a route id, or answer `404` like the edit page does.
fn record_id(raw: &str) -> laravel::Result<i64> {
    raw.parse().map_err(|_| laravel::abort(404))
}

/// Enforce a permission predicate, or answer `403`.
pub(crate) fn require(admin: &Admin, allowed: impl FnOnce(&Admin) -> bool) -> laravel::Result<()> {
    if allowed(admin) {
        Ok(())
    } else {
        Err(laravel::abort(403))
    }
}

/// Whether the request asks for an Inertia response.
pub(crate) fn is_inertia(request: &Request) -> bool {
    request.header("x-inertia").is_some()
}

/// The request body as the write handlers read it: JSON object or form
/// fields. For non-JSON bodies the query-string fields are merged in (body
/// values win), like the Go adapter's `readBodyData`.
///
/// # Errors
///
/// A message when the body does not decode into an object (a JSON array or
/// scalar). A malformed JSON body is rejected by the framework as a `400`
/// before the handler runs; an oversized body as a `413`.
pub(crate) fn request_data(request: &Request) -> Result<Map<String, Value>, String> {
    let content_type = request
        .header("content-type")
        .unwrap_or_default()
        .to_ascii_lowercase();
    // A JSON body that is not an object (array, scalar) is a bad request; the
    // framework parses JSON input leniently into "no input", which would
    // silently act as an empty object. `null` is an empty object, like Go.
    if content_type.contains("application/json")
        && let Some(bytes) = request.content()
    {
        let trimmed = bytes
            .split_at(
                bytes
                    .iter()
                    .position(|byte| !byte.is_ascii_whitespace())
                    .unwrap_or(bytes.len()),
            )
            .1;
        if !trimmed.is_empty() && trimmed != b"null" && !trimmed.starts_with(b"{") {
            return Err("invalid request body".to_owned());
        }
    }
    let mut data: Map<String, Value> = request
        .parse()
        .map_err(|_| "invalid request body".to_owned())?;
    if !content_type.contains("application/json") {
        let query: BTreeMap<String, String> =
            serde_urlencoded::from_str(request.uri().query().unwrap_or_default())
                .unwrap_or_default();
        for (key, value) in query {
            data.entry(key).or_insert(Value::String(value));
        }
    }
    Ok(data)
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

/// The `422` answer for a submission with no writable column left: nothing
/// would be inserted or updated, so no success flash may be reported.
///
/// The error is keyed `_form`; the UI shows keys that address no field as a
/// form-level summary.
fn nothing_to_save(request: &Request) -> Response {
    validation_error(
        request,
        BTreeMap::from([(
            "_form".to_owned(),
            vec!["Нет данных для сохранения.".to_owned()],
        )]),
    )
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
    require(&admin, |admin| admin.can_create(&resource))?;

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

    let relations = relation::relation_values(&resource, &data, SaveMode::Create);
    let mut values = writable_values(&resource, &data, SaveMode::Create);
    apply_readonly_defaults(&connection, &resource, &mut values).await;
    if values.is_empty() {
        return Ok(nothing_to_save(&request));
    }
    if relations.is_empty() {
        connection
            .table(resource.table.as_str())
            .insert(to_db_values(&values))
            .await?;
    } else {
        // The parent row and its relation sync commit or roll back together.
        connection
            .transaction(async |_transaction| {
                let id = connection
                    .table(resource.table.as_str())
                    .insert_get_id(to_db_values(&values), "id")
                    .await?;
                save_form_relations(&admin, &resource, &id.to_string(), &relations, &connection)
                    .await?;
                Ok(())
            })
            .await?;
    }

    flash_redirect(&admin, &resource, "flashCreate", "создано")
}

/// Add the schema defaults of read-only fields to a create.
///
/// HTTP values of read-only fields never reach `values`, so the default always
/// wins: a submitted value can neither suppress nor override it. A default is
/// dropped when its field is not a physical column of the table (a virtual
/// display field would become an unknown INSERT column).
pub(crate) async fn apply_readonly_defaults(
    connection: &laravel::db::Connection,
    resource: &Resource,
    values: &mut BTreeMap<String, Value>,
) {
    for (name, default) in readonly_defaults(resource) {
        if values.contains_key(&name) {
            continue;
        }
        let is_column = connection
            .schema()
            .has_column(resource.table.clone(), name.clone())
            .await
            .unwrap_or(false);
        if is_column {
            values.insert(name, default);
        }
    }
}

/// `PUT|PATCH /admin/{resource}/{id}`: validate, whitelist and update a record.
pub(crate) async fn update(
    admin: Arc<Admin>,
    name: String,
    raw_id: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require(&admin, |admin| admin.can_update(&resource))?;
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

    let relations = relation::relation_values(&resource, &data, SaveMode::Update);
    let values = writable_values(&resource, &data, SaveMode::Update);
    if values.is_empty() {
        return Ok(nothing_to_save(&request));
    }
    if relations.is_empty() {
        connection
            .table(resource.table.as_str())
            .filter(col("id").eq(id))
            .update(to_db_values(&values))
            .await?;
    } else {
        // The parent row and its relation sync commit or roll back together.
        connection
            .transaction(async |_transaction| {
                connection
                    .table(resource.table.as_str())
                    .filter(col("id").eq(id))
                    .update(to_db_values(&values))
                    .await?;
                save_form_relations(&admin, &resource, &id.to_string(), &relations, &connection)
                    .await?;
                Ok(())
            })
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
    require(&admin, |admin| admin.can_delete(&resource))?;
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

/// `POST /admin/{resource}/bulk-delete`: delete the selected ids.
///
/// The body carries `ids` as a JSON array (Inertia's `router.post`), a form
/// array or a comma-separated string. Ids that are not integers are ignored,
/// as is an empty selection.
pub(crate) async fn bulk_delete(
    admin: Arc<Admin>,
    name: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;
    require(&admin, |admin| admin.can_delete(&resource))?;

    let data: Map<String, Value> = request.parse()?;
    let ids = parse_ids(&data);
    if !ids.is_empty() {
        let connection = db::default_connection()?;
        connection
            .table(resource.table.as_str())
            .filter(col("id").is_in(ids))
            .delete()
            .await?;
    }

    flash_redirect(&admin, &resource, "flashDelete", "удалено выбранное")
}

/// The integer primary keys in a submitted `ids` value.
fn parse_ids(data: &Map<String, Value>) -> Vec<i64> {
    fn push(value: &Value, out: &mut Vec<i64>) {
        let id = match value {
            Value::Number(number) => number.as_i64(),
            Value::String(text) => text.trim().parse().ok(),
            _ => None,
        };
        if let Some(id) = id {
            out.push(id);
        }
    }

    let mut ids = Vec::new();
    match data.get("ids") {
        Some(Value::Array(items)) => {
            for item in items {
                push(item, &mut ids);
            }
        }
        Some(Value::String(text)) => {
            for part in text.split(',') {
                push(&Value::String(part.trim().to_owned()), &mut ids);
            }
        }
        Some(other) => push(other, &mut ids),
        None => {}
    }
    ids.sort_unstable();
    ids.dedup();
    ids
}

/// Resolve the resource and relation manager named by the URL, plus the
/// paging/search controls of the request.
fn relation_context(
    admin: &Admin,
    name: &str,
    owner_id: &str,
    relation_name: &str,
    raw_query: &str,
) -> laravel::Result<(Resource, RelationContext)> {
    let resource = resource(admin, name)?;
    let field = flatten_fields(resource.form.as_ref())
        .get(relation_name)
        .cloned()
        .ok_or_else(|| laravel::abort(404))?;
    let context = manager_context(admin, &resource, owner_id, &field, raw_query)?;
    Ok((resource, context))
}

/// Build the relation context of one manager field: its schema, the owner and
/// the optionally resolved related resource.
fn manager_context(
    admin: &Admin,
    resource: &Resource,
    owner_id: &str,
    field: &FieldSchema,
    raw_query: &str,
) -> laravel::Result<RelationContext> {
    let manager = RelationManager::from_field(field).ok_or_else(|| laravel::abort(404))?;
    let related = match manager.resource.as_deref() {
        Some(key) => admin
            .loader()
            .get(key)
            .map_err(|error| schema_error(&error))?,
        None => None,
    };
    let (limit, offset, search) = parse_relation_page(raw_query);
    Ok(RelationContext {
        manager,
        owner: resource.clone(),
        owner_id: owner_id.to_owned(),
        related,
        limit,
        offset,
        search,
        all_rows: false,
    })
}

/// Sync the relation-manager fields of a main-form submission inside the
/// parent write transaction (the Go adapter's `saveRelations`).
async fn save_form_relations(
    admin: &Admin,
    resource: &Resource,
    owner_id: &str,
    payloads: &BTreeMap<String, Value>,
    connection: &laravel::db::Connection,
) -> laravel::Result<()> {
    let fields = flatten_fields(resource.form.as_ref());
    for (name, raw) in payloads {
        let Some(field) = fields.get(name) else {
            continue;
        };
        let context = manager_context(admin, resource, owner_id, field, "")?;
        let context = with_nested_related(context, field);
        relation::save_relation(connection, &context, raw).await?;
    }
    Ok(())
}

/// A relation declared on a repeater/nestedform field declares its child
/// columns in the field's nested `form:` when no related resource resolves.
fn with_nested_related(mut context: RelationContext, field: &FieldSchema) -> RelationContext {
    if context.related.is_none() {
        let nested = nested_fields(field);
        if !nested.is_empty() {
            context.related = Some(Resource {
                resource: context.manager.resource.clone().unwrap_or_default(),
                table: context.manager.related_table.clone(),
                form: Some(FormSchema {
                    fields: nested,
                    ..FormSchema::default()
                }),
                ..Resource::default()
            });
        }
    }
    context
}

/// The ids of an `attach` payload: an array (`["1", 2]`) or one non-empty
/// string, like the Go adapter's `relationIDs`.
fn relation_ids(value: &Value) -> Option<Vec<String>> {
    match value {
        Value::Array(items) => Some(
            items
                .iter()
                .map(|item| match item {
                    Value::String(text) => text.clone(),
                    Value::Number(number) => number.to_string(),
                    _ => String::new(),
                })
                .collect(),
        ),
        Value::String(text) if !text.is_empty() => Some(vec![text.clone()]),
        _ => None,
    }
}

/// `GET /admin/{resource}/{id}/{relation}`: attached records and available
/// options, as plain JSON.
pub(crate) async fn relation_index(
    admin: Arc<Admin>,
    name: String,
    owner_id: String,
    relation: String,
    request: Request,
) -> laravel::Result<Response> {
    let (resource, context) = relation_context(
        &admin,
        &name,
        &owner_id,
        &relation,
        request.uri().query().unwrap_or_default(),
    )?;
    require(&admin, |admin| admin.can("manage", &resource))?;

    let connection = db::default_connection()?;
    let data = relation::relation_data(&connection, &context)
        .await
        .map_err(|error| laravel::abort_with(500, error.to_string()))?;
    Ok(Response::new(Json(data)))
}

/// `POST /admin/{resource}/{id}/{relation}`: attach the submitted ids (one
/// transaction for the whole list) and answer the refreshed relation data.
pub(crate) async fn relation_store(
    admin: Arc<Admin>,
    name: String,
    owner_id: String,
    relation: String,
    request: Request,
) -> laravel::Result<Response> {
    let (resource, context) = relation_context(
        &admin,
        &name,
        &owner_id,
        &relation,
        request.uri().query().unwrap_or_default(),
    )?;
    require(&admin, |admin| {
        admin.can("manage", &resource) && admin.can_model("create", &resource)
    })?;

    let body: Map<String, Value> = request.parse()?;
    // A `data` payload creates a related record; allowCreate: false refuses it.
    // Check before any side effect: an attach loop must not run for a request
    // that then fails.
    let data = match body.get("data") {
        None | Some(Value::Null) => None,
        Some(Value::Object(data)) => Some(data),
        Some(_) => {
            return Err(laravel::abort_with(400, "relation: data must be an object"));
        }
    };
    if data.is_some() && !context.manager.allow_create.unwrap_or(true) {
        return Err(laravel::abort(403));
    }
    let connection = db::default_connection()?;
    if let Some(ids) = body.get("attach").and_then(relation_ids) {
        let empty = Map::new();
        let pivot = body
            .get("pivot")
            .and_then(Value::as_object)
            .unwrap_or(&empty);
        relation::attach_all(&connection, &context, &ids, pivot)
            .await
            .map_err(|error| laravel::abort_with(400, error.to_string()))?;
    }
    if let Some(data) = data {
        relation::create_related(&connection, &context, data)
            .await
            .map_err(|error| laravel::abort_with(400, error.to_string()))?;
    }

    let data = relation::relation_data(&connection, &context)
        .await
        .map_err(|error| laravel::abort_with(500, error.to_string()))?;
    Ok(Response::new(Json(data)))
}

/// `PUT /admin/{resource}/{id}/{relation}/{relatedId}`: update the pivot
/// columns and/or the related record.
pub(crate) async fn relation_update(
    admin: Arc<Admin>,
    name: String,
    owner_id: String,
    relation: String,
    related_id: String,
    request: Request,
) -> laravel::Result<Response> {
    let (resource, context) = relation_context(
        &admin,
        &name,
        &owner_id,
        &relation,
        request.uri().query().unwrap_or_default(),
    )?;
    require(&admin, |admin| {
        admin.can("manage", &resource) && admin.can_model("update", &resource)
    })?;

    let body: Map<String, Value> = request.parse()?;
    let connection = db::default_connection()?;
    let mut updated = false;
    match body.get("pivot") {
        None | Some(Value::Null) => {}
        Some(Value::Object(pivot)) => {
            relation::update_pivot(&connection, &context, &related_id, pivot)
                .await
                .map_err(|error| laravel::abort_with(400, error.to_string()))?;
            updated = true;
        }
        Some(_) => {
            return Err(laravel::abort_with(
                400,
                "relation: pivot must be an object",
            ));
        }
    }
    match body.get("data") {
        None | Some(Value::Null) => {}
        Some(Value::Object(data)) => {
            relation::update_related(&connection, &context, &related_id, data)
                .await
                .map_err(|error| laravel::abort_with(400, error.to_string()))?;
            updated = true;
        }
        Some(_) => return Err(laravel::abort_with(400, "relation: data must be an object")),
    }
    if !updated {
        // Backwards-compatible: the request body itself was the related record.
        relation::update_related(&connection, &context, &related_id, &body)
            .await
            .map_err(|error| laravel::abort_with(400, error.to_string()))?;
    }

    let data = relation::relation_data(&connection, &context)
        .await
        .map_err(|error| laravel::abort_with(500, error.to_string()))?;
    Ok(Response::new(Json(data)))
}

/// `DELETE /admin/{resource}/{id}/{relation}/{relatedId}`: detach a pivot row,
/// or delete the related record (children, `belongsTo`/`morphTo` targets).
pub(crate) async fn relation_destroy(
    admin: Arc<Admin>,
    name: String,
    owner_id: String,
    relation: String,
    related_id: String,
) -> laravel::Result<Response> {
    let (resource, context) = relation_context(&admin, &name, &owner_id, &relation, "")?;
    require(&admin, |admin| {
        admin.can("manage", &resource) && admin.can_model("delete", &resource)
    })?;
    if !context.manager.allow_detach.unwrap_or(true) {
        return Err(laravel::abort(403));
    }

    let connection = db::default_connection()?;
    if context.manager.is_pivot_kind() {
        relation::detach(&connection, &context, &related_id).await
    } else {
        relation::delete_related(&connection, &context, &related_id).await
    }
    .map_err(|error| laravel::abort_with(400, error.to_string()))?;
    let data = relation::relation_data(&connection, &context)
        .await
        .map_err(|error| laravel::abort_with(500, error.to_string()))?;
    Ok(Response::new(Json(data)))
}

/// The one-file multipart form of `POST /admin/upload`.
///
/// Decoding an [`UploadedFile`] goes through the framework's validation, which
/// writes the upload to a temporary file. The target disk is configuration
/// only: a submitted `disk` field has no slot here and is ignored.
#[derive(serde::Deserialize, laravel::validation::Validate)]
#[validate(anyone)]
struct UploadForm {
    #[validate(required, file)]
    file: UploadedFile,
}

/// `POST /admin/upload`: store one uploaded file on the configured disk.
///
/// Answers `{url, path, name, size, disk}`: `url` is served by the upload route,
/// `path` is the file's path on the disk and `name` its last segment. The
/// `?resource=` query scope requires that resource's `manage` permission; an
/// `upload_permission` guards unscoped uploads when configured.
///
/// When the request names a schema field (`?resource=<name>&field=<field>`)
/// and the field resolves, its `accept` and `maxSize` are enforced (`415` /
/// `413`), like the Go adapter. This is input validation, not a security
/// boundary: a client that omits `field` skips the field checks, and the
/// framework's global body limit applies in every case. An unresolvable
/// `?field=` is a `400`, never a silent fallback.
pub(crate) async fn upload(admin: Arc<Admin>, request: Request) -> laravel::Result<Response> {
    authorize_upload(&admin, &request)?;
    let field = upload_field(&admin, &request)?;

    let form: UploadForm = request.validate().await?;
    if let Some(field) = &field {
        check_upload_field(field, &form.file)?;
    }
    let disk_name = admin.upload_disk().map(str::to_owned);
    let pending = form.file.store(admin.upload_dir());
    let pending = match &disk_name {
        Some(disk) => pending.disk(disk.clone()),
        None => pending,
    };
    let path = pending.await?;
    let name = path.rsplit('/').next().unwrap_or(&path).to_owned();

    Ok(Response::new(Json(serde_json::json!({
        "url": format!("{}/{}", admin.upload_url(), name),
        "path": path,
        "name": name,
        "size": form.file.size(),
        "disk": disk_name,
    }))))
}

/// The query string parameters of a request, decoded.
fn query_params(request: &Request) -> BTreeMap<String, String> {
    serde_urlencoded::from_str(request.uri().query().unwrap_or_default()).unwrap_or_default()
}

/// The schema field named by `?resource=` and `?field=`, if the request names
/// one: `Ok(None)` without a field, `400` when a field was requested but cannot
/// be resolved (unknown resource or field), like the Go adapter.
fn upload_field(admin: &Admin, request: &Request) -> laravel::Result<Option<FieldSchema>> {
    let params = query_params(request);
    let Some(name) = params.get("field").filter(|name| !name.is_empty()) else {
        return Ok(None);
    };
    let Some(resource) = params.get("resource").filter(|name| !name.is_empty()) else {
        return Err(laravel::abort_with(400, "unknown upload field"));
    };
    let resource = admin
        .loader()
        .get(resource)
        .map_err(|error| schema_error(&error))?;
    resource
        .and_then(|resource| find_upload_field(&resource, name))
        .map(Some)
        .ok_or_else(|| laravel::abort_with(400, "unknown upload field"))
}

/// Enforce one field's upload limits: `maxSize` (kilobytes, `413`) and
/// `accept` (`415`).
///
/// `accept` tokens match the file name's extension (`.pdf`, `pdf`) or the
/// content sniffed from the bytes (`image/*`, `application/pdf`); the
/// client-declared content type is never trusted, as in the Go adapter.
fn check_upload_field(field: &FieldSchema, file: &UploadedFile) -> laravel::Result<()> {
    if let Some(max_size) = field.max_size {
        let max_bytes = max_size.saturating_mul(1024);
        if max_bytes > 0 && file.size() > max_bytes {
            return Err(laravel::abort_with(
                StatusCode::PAYLOAD_TOO_LARGE,
                "file exceeds field maxSize",
            ));
        }
    }
    if let Some(accept) = field
        .accept
        .as_deref()
        .map(str::trim)
        .filter(|accept| !accept.is_empty())
    {
        let sniffed = sniffed_content_type(file);
        if !accept_matches(accept, file.client_name(), sniffed.as_deref()) {
            return Err(laravel::abort_with(
                StatusCode::UNSUPPORTED_MEDIA_TYPE,
                "file type not allowed",
            ));
        }
    }
    Ok(())
}

/// The content type of the uploaded bytes: what `infer` recognizes, or
/// `text/plain` for text (Go's `http.DetectContentType` does the same, and
/// `infer` has no plain-text format) and `application/octet-stream` otherwise.
fn sniffed_content_type(file: &UploadedFile) -> Option<String> {
    if let Some(kind) = file.content_type() {
        return Some(kind.to_owned());
    }
    use std::io::Read;
    let mut head = [0u8; 512];
    let mut handle = std::fs::File::open(file.path()).ok()?;
    let read = handle.read(&mut head).ok()?;
    let head = &head[..read];
    let text = !head.contains(&0)
        && match std::str::from_utf8(head) {
            Ok(_) => true,
            // A multi-byte character cut by the 512-byte boundary is still text.
            Err(error) => error.error_len().is_none(),
        };
    Some(if text {
        "text/plain".to_owned()
    } else {
        "application/octet-stream".to_owned()
    })
}

/// Whether a file satisfies an HTML `input[accept]` list: `.pdf`/`pdf` tokens
/// match the file name's extension, `image/*`/`application/pdf` tokens match
/// the sniffed content type.
fn accept_matches(accept: &str, filename: &str, sniffed: Option<&str>) -> bool {
    let extension = filename
        .rsplit_once('.')
        .map(|(_, extension)| extension.to_ascii_lowercase())
        .unwrap_or_default();
    let actual = sniffed
        .unwrap_or_default()
        .split(';')
        .next()
        .unwrap_or_default()
        .trim()
        .to_ascii_lowercase();
    for raw in accept.split(',') {
        let token = raw.trim().to_ascii_lowercase();
        if token.is_empty() {
            continue;
        }
        if let Some(extension_token) = token.strip_prefix('.') {
            if extension == extension_token {
                return true;
            }
        } else if token.contains('/') {
            if mime_matches(&token, &actual) {
                return true;
            }
        } else if extension == token {
            return true;
        }
    }
    false
}

/// Whether a sniffed MIME type matches an accept token, wildcards included.
fn mime_matches(pattern: &str, actual: &str) -> bool {
    if pattern == actual {
        return true;
    }
    match pattern.strip_suffix('*') {
        Some(prefix) => actual.starts_with(prefix),
        None => false,
    }
}

/// Enforce the upload permission scope shared by the upload and serve
/// endpoints, or answer `403`.
///
/// A configured `upload_permission` is always required; otherwise a
/// `?resource=` scope requires that resource's `manage` permission; otherwise
/// the endpoint is public (stored names are unguessable capabilities, like
/// October's public uploads).
fn authorize_upload(admin: &Admin, request: &Request) -> laravel::Result<()> {
    let params = query_params(request);

    if let Some(required) = admin.upload_permission() {
        return if admin.has_permission(required) {
            Ok(())
        } else {
            Err(laravel::abort(403))
        };
    }
    if let Some(name) = params.get("resource") {
        let resource = admin
            .loader()
            .get(name)
            .map_err(|error| schema_error(&error))?;
        return match resource {
            Some(resource) if admin.can("manage", &resource) => Ok(()),
            _ => Err(laravel::abort(403)),
        };
    }
    Ok(())
}

/// `GET /_quaestor/uploads/{file}`: serve a stored upload from the disk.
///
/// The file name is one path segment: slashes, `..` and an empty name are
/// `404`. Reads are guarded like uploads ([`authorize_upload`]). The
/// framework's file response sets the content type, `nosniff` and a
/// sandboxing CSP, and supports range and `HEAD` requests; active content
/// (HTML, SVG, XML, JavaScript) is additionally forced to download, as in the
/// Go adapter, so an upload can never render inline in the admin origin.
pub(crate) async fn serve_upload(
    admin: Arc<Admin>,
    file: String,
    request: Request,
) -> laravel::Result<Response> {
    authorize_upload(&admin, &request)?;
    if file.is_empty() || file == "." || file == ".." || file.contains(['/', '\\']) {
        return Err(laravel::abort(404));
    }
    let disk = upload_disk(&admin)?;
    let path = format!("{}/{}", admin.upload_dir(), file);
    let response = if is_active_content(&file) {
        disk.download(&path)?
    } else {
        disk.response(&path)?
    };
    Ok(response.into_response())
}

/// Whether a stored file extension is active content that must not render
/// inline in the admin origin (stored XSS).
fn is_active_content(file: &str) -> bool {
    let extension = file
        .rsplit_once('.')
        .map(|(_, extension)| extension.to_ascii_lowercase())
        .unwrap_or_default();
    matches!(
        extension.as_str(),
        "html" | "htm" | "xhtml" | "svg" | "xml" | "js" | "mjs"
    )
}

fn upload_disk(admin: &Admin) -> laravel::Result<storage::Disk> {
    match admin.upload_disk() {
        Some(name) => storage::disk(name),
        None => storage::default_disk(),
    }
}

#[cfg(test)]
mod tests {
    use super::accept_matches;

    #[test]
    fn accept_tokens_match_extensions_and_sniffed_mime_types() {
        // Extension tokens: with or without the dot, case-insensitive.
        assert!(accept_matches(".pdf", "report.PDF", None));
        assert!(accept_matches("pdf", "report.pdf", None));
        assert!(!accept_matches(".pdf", "report.txt", None));

        // MIME tokens match the sniffed type, never the file name.
        assert!(accept_matches("image/*", "photo.bin", Some("image/png")));
        assert!(accept_matches(
            "image/png",
            "photo.bin",
            Some("image/png; charset=binary")
        ));
        assert!(
            !accept_matches("image/*", "photo.png", Some("text/plain")),
            "the client's file name is not a type claim"
        );
        assert!(accept_matches("text/plain", "note.txt", Some("text/plain")));
        assert!(
            !accept_matches("image/*", "photo.png", None),
            "no sniffed type matches no MIME token"
        );

        // A list matches when any token does.
        assert!(accept_matches(".pdf, image/*", "x.png", Some("image/png")));
        assert!(!accept_matches("", "x.png", Some("image/png")));
        assert!(!accept_matches(" , ", "x.png", Some("image/png")));
    }
}
