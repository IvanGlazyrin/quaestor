//! Record actions: the October-style `onXxx` handlers behind
//! `POST {base}/{resource}/{id}/actions/{handler}`.
//!
//! A resource declares a `button` field whose `attributes.data-request` names
//! a handler (`onSave`, `onDelete`, `onMove`, ...); the UI posts to the
//! record's action URL and a handler registered on
//! [`Admin::action`](crate::Admin::action) answers - per resource, or `"*"`
//! for every resource. The handler receives an [`ActionContext`] (the
//! resolved resource, the record id, the decoded body and a request snapshot)
//! and returns an [`ActionResult`]: optional `data`, a `redirect` URL and a
//! `flash` toast.
//!
//! The route requires the resource's `manage` permission; on top of that the
//! handler requires its `modelUpdate` permission unless
//! [`Admin::action_permission`](crate::Admin::action_permission) overrides it
//! (a `model*` slot name, a literal key, or `""` for none).
//!
//! A handler error answers `500` and a panic is caught the same way (a panic
//! never crashes the request): both are logged to stderr, a panic with the
//! stack trace captured at the panic site. The client never receives the
//! stack - only the message, and only in dev mode.

use std::cell::RefCell;
use std::collections::BTreeMap;
use std::fmt;
use std::panic::{self, AssertUnwindSafe};
use std::sync::{Arc, OnceLock};

use laravel::db::{self, col};
use laravel::http::{Json, Request, Response, StatusCode};
use serde::Serialize;
use serde_json::{Map, Value};

use crate::Admin;
use crate::handlers::{request_data, resource};
use crate::schema::Resource;

/// A request snapshot handed to an action handler.
///
/// The live [`Request`] is owned by the route handler, so the handler gets the
/// parts an action reads (method, path, query and headers) as owned data.
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct ActionRequest {
    pub method: String,
    pub path: String,
    pub query: String,
    pub headers: BTreeMap<String, String>,
}

impl ActionRequest {
    /// Snapshot the request's method, path, query string and headers.
    #[must_use]
    pub fn from_request(request: &Request) -> Self {
        Self {
            method: request.method().as_str().to_owned(),
            path: request.path().to_owned(),
            query: request.uri().query().unwrap_or_default().to_owned(),
            headers: request
                .headers()
                .iter()
                .filter_map(|(name, value)| {
                    Some((name.as_str().to_owned(), value.to_str().ok()?.to_owned()))
                })
                .collect(),
        }
    }
}

/// What an action handler receives.
#[derive(Clone, Debug)]
pub struct ActionContext {
    /// The resolved resource (form/list hooks already applied).
    pub resource: Resource,
    /// The record id from the path; the record existed when the handler ran.
    pub id: String,
    /// The decoded request body (a JSON object or form fields).
    pub data: Map<String, Value>,
    /// A snapshot of the request (method, path, query, headers).
    pub request: ActionRequest,
}

/// A toast message for the UI.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize)]
pub struct ActionFlash {
    /// `success` | `error` | `info` | `warning`; unknown types show as info.
    #[serde(rename = "type", skip_serializing_if = "Option::is_none")]
    pub flash_type: Option<String>,
    pub message: String,
}

impl ActionFlash {
    /// A flash of any type.
    #[must_use]
    pub fn new(flash_type: impl Into<String>, message: impl Into<String>) -> Self {
        Self {
            flash_type: Some(flash_type.into()),
            message: message.into(),
        }
    }

    /// A success toast.
    #[must_use]
    pub fn success(message: impl Into<String>) -> Self {
        Self::new("success", message)
    }

    /// An error toast.
    #[must_use]
    pub fn error(message: impl Into<String>) -> Self {
        Self::new("error", message)
    }
}

/// What an action handler tells the UI to do after it ran.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize)]
pub struct ActionResult {
    /// Returned to the caller as-is. The UI does not merge it into props: with
    /// `data-request-update` it reloads the page and the server rebuilds them.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub data: Option<Map<String, Value>>,
    /// Navigate the browser to this URL after the action.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub redirect: Option<String>,
    /// Show a toast in the UI.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub flash: Option<ActionFlash>,
}

impl ActionResult {
    /// An empty result.
    #[must_use]
    pub fn new() -> Self {
        Self::default()
    }

    /// Attach data for the caller.
    #[must_use]
    pub fn data(mut self, data: Map<String, Value>) -> Self {
        self.data = Some(data);
        self
    }

    /// Navigate the browser to `redirect` afterwards.
    #[must_use]
    pub fn redirect(mut self, redirect: impl Into<String>) -> Self {
        self.redirect = Some(redirect.into());
        self
    }

    /// Show `flash` as a toast.
    #[must_use]
    pub fn flash(mut self, flash: ActionFlash) -> Self {
        self.flash = Some(flash);
        self
    }
}

/// The error an action handler returns: the transport answers `500`.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct ActionError {
    message: String,
}

impl ActionError {
    /// An error with a human-readable message.
    #[must_use]
    pub fn new(message: impl Into<String>) -> Self {
        Self {
            message: message.into(),
        }
    }

    /// The message.
    #[must_use]
    pub fn message(&self) -> &str {
        &self.message
    }
}

impl fmt::Display for ActionError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.message)
    }
}

impl std::error::Error for ActionError {}

impl From<String> for ActionError {
    fn from(message: String) -> Self {
        Self::new(message)
    }
}

impl From<&str> for ActionError {
    fn from(message: &str) -> Self {
        Self::new(message)
    }
}

/// The result of one action handler.
pub type ActionOutcome = Result<ActionResult, ActionError>;

/// One registered action handler.
#[derive(Clone)]
pub struct ActionHandler(Arc<dyn Fn(ActionContext) -> ActionOutcome + Send + Sync>);

impl ActionHandler {
    /// Wrap a handler function.
    pub fn new(action: impl Fn(ActionContext) -> ActionOutcome + Send + Sync + 'static) -> Self {
        Self(Arc::new(action))
    }

    /// Run the handler.
    pub fn call(&self, context: ActionContext) -> ActionOutcome {
        (self.0)(context)
    }
}

impl fmt::Debug for ActionHandler {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("ActionHandler")
    }
}

impl<F> From<F> for ActionHandler
where
    F: Fn(ActionContext) -> ActionOutcome + Send + Sync + 'static,
{
    fn from(action: F) -> Self {
        Self::new(action)
    }
}

/// The action handlers and their permission overrides, keyed by resource
/// (`"*"` is the fallback for every resource) and handler name.
#[derive(Clone, Default)]
pub struct ActionRegistry {
    handlers: BTreeMap<String, BTreeMap<String, ActionHandler>>,
    permissions: BTreeMap<String, BTreeMap<String, String>>,
}

impl ActionRegistry {
    /// An empty registry.
    #[must_use]
    pub fn new() -> Self {
        Self::default()
    }

    /// Register `handler` for `resource` (`"*"` = every resource). Registering
    /// the same pair again replaces the handler.
    pub fn register(
        &mut self,
        resource: impl Into<String>,
        handler: impl Into<String>,
        action: ActionHandler,
    ) {
        self.handlers
            .entry(resource.into())
            .or_default()
            .insert(handler.into(), action);
    }

    /// Override the permission `handler` checks on `resource`.
    pub fn register_permission(
        &mut self,
        resource: impl Into<String>,
        handler: impl Into<String>,
        key: impl Into<String>,
    ) {
        self.permissions
            .entry(resource.into())
            .or_default()
            .insert(handler.into(), key.into());
    }

    /// The handler for a resource+handler: the exact registration wins over
    /// the `"*"` fallback.
    #[must_use]
    pub fn action(&self, resource: &str, handler: &str) -> Option<&ActionHandler> {
        if handler.is_empty() {
            return None;
        }
        self.handlers
            .get(resource)
            .and_then(|handlers| handlers.get(handler))
            .or_else(|| {
                self.handlers
                    .get("*")
                    .and_then(|handlers| handlers.get(handler))
            })
    }

    /// The registered permission override for a resource+handler (exact,
    /// then `"*"`).
    #[must_use]
    pub fn permission(&self, resource: &str, handler: &str) -> Option<&str> {
        if handler.is_empty() {
            return None;
        }
        self.permissions
            .get(resource)
            .and_then(|permissions| permissions.get(handler).map(String::as_str))
            .or_else(|| {
                self.permissions
                    .get("*")
                    .and_then(|permissions| permissions.get(handler).map(String::as_str))
            })
    }

    /// Every resource named by a registration, for diagnostics.
    #[must_use]
    pub fn targets(&self) -> Vec<&str> {
        let mut targets: Vec<&str> = self
            .handlers
            .keys()
            .chain(self.permissions.keys())
            .map(String::as_str)
            .collect();
        targets.sort_unstable();
        targets.dedup();
        targets
    }
}

impl fmt::Debug for ActionRegistry {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("ActionRegistry")
            .field("handlers", &self.handlers)
            .field("permissions", &self.permissions)
            .finish()
    }
}

/// The JSON envelope of the action endpoint.
#[derive(Debug, Serialize)]
struct ActionEnvelope {
    ok: bool,
    handler: String,
    #[serde(flatten)]
    result: ActionResult,
    #[serde(skip_serializing_if = "Option::is_none")]
    error: Option<String>,
}

/// `POST {base}/{resource}/{id}/actions/{handler}`: run the registered action
/// for one record.
///
/// Errors answer a JSON envelope `{ok: false, handler, error}`: `404` for an
/// unknown handler or record, `403` for a missing permission, `400` for an
/// unreadable body (the framework answers `413` for an oversized one before
/// the handler runs), `500` for a failing or panicking handler.
pub(crate) async fn run(
    admin: Arc<Admin>,
    name: String,
    id: String,
    handler: String,
    request: Request,
) -> laravel::Result<Response> {
    let resource = resource(&admin, &name)?;

    // The action route is a mutation: `manage` at the controller level...
    if !admin.can("manage", &resource) {
        return Ok(error_response(
            StatusCode::FORBIDDEN,
            &handler,
            "forbidden".to_owned(),
        ));
    }
    let Some(action) = admin.action_handler(&resource.resource, &handler) else {
        return Ok(error_response(
            StatusCode::NOT_FOUND,
            &handler,
            "unknown action handler".to_owned(),
        ));
    };
    // ...and the handler's own model permission (default `modelUpdate`).
    if let Some(required) = admin.action_permission_key(&resource, &handler)
        && !admin.has_permission(&required)
    {
        return Ok(error_response(
            StatusCode::FORBIDDEN,
            &handler,
            "forbidden".to_owned(),
        ));
    }

    let data = match request_data(&request) {
        Ok(data) => data,
        Err(message) => {
            return Ok(error_response(StatusCode::BAD_REQUEST, &handler, message));
        }
    };

    // A record action targets one saved record: a missing id or row is a 404
    // before the handler runs.
    let Ok(record_id) = id.parse::<i64>() else {
        return Ok(error_response(
            StatusCode::NOT_FOUND,
            &handler,
            "record not found".to_owned(),
        ));
    };
    let connection = db::default_connection()?;
    let exists = connection
        .table(resource.table.as_str())
        .filter(col("id").eq(record_id))
        .exists()
        .await;
    match exists {
        Err(error) => {
            eprintln!("[quaestor] action `{handler}` on `{name}/{id}`: find error: {error}");
            return Ok(error_response(
                StatusCode::INTERNAL_SERVER_ERROR,
                &handler,
                "find error".to_owned(),
            ));
        }
        Ok(false) => {
            return Ok(error_response(
                StatusCode::NOT_FOUND,
                &handler,
                "record not found".to_owned(),
            ));
        }
        Ok(true) => {}
    }

    let context = ActionContext {
        resource,
        id,
        data,
        request: ActionRequest::from_request(&request),
    };
    match call_action(&action, context) {
        Ok(result) => Ok(Response::new(Json(ActionEnvelope {
            ok: true,
            handler,
            result,
            error: None,
        }))),
        Err(failure) => {
            let (message, stack) = failure.into_parts();
            match &stack {
                Some(stack) => {
                    eprintln!("[quaestor] action `{handler}` panicked: {message}\n{stack}");
                }
                None => {
                    eprintln!("[quaestor] action `{handler}` failed: {message}");
                }
            }
            let error = if admin.loader().is_dev() {
                format!("action error: {message}")
            } else {
                "action error".to_owned()
            };
            Ok(error_response(
                StatusCode::INTERNAL_SERVER_ERROR,
                &handler,
                error,
            ))
        }
    }
}

/// The JSON error envelope of the endpoint.
fn error_response(status: StatusCode, handler: &str, error: String) -> Response {
    Response::new(Json(ActionEnvelope {
        ok: false,
        handler: handler.to_owned(),
        result: ActionResult::default(),
        error: Some(error),
    }))
    .with_status(status)
}

/// How one action handler failed.
#[derive(Debug, Clone, PartialEq, Eq)]
enum ActionFailure {
    /// The handler returned an error.
    Handler(String),
    /// The handler panicked: the message and the stack captured at the panic
    /// site.
    Panic { message: String, stack: String },
}

impl ActionFailure {
    /// The failure message and, for a panic, its stack.
    fn into_parts(self) -> (String, Option<String>) {
        match self {
            Self::Handler(message) => (message, None),
            Self::Panic { message, stack } => (message, Some(stack)),
        }
    }
}

/// Run one handler, converting a panic into a failure so the transport can
/// answer `500` instead of crashing the request.
fn call_action(
    action: &ActionHandler,
    context: ActionContext,
) -> Result<ActionResult, ActionFailure> {
    install_panic_hook();
    CAPTURE.with(|slot| *slot.borrow_mut() = None);
    let outcome = panic::catch_unwind(AssertUnwindSafe(|| action.call(context)));
    let capture = CAPTURE.with(|slot| slot.borrow_mut().take());
    match outcome {
        Ok(Ok(result)) => Ok(result),
        Ok(Err(error)) => Err(ActionFailure::Handler(error.message)),
        Err(payload) => {
            let message = match &capture {
                Some(captured) => captured.message.clone(),
                None => panic_message(payload.as_ref()),
            };
            let stack = capture
                .map(|captured| captured.backtrace)
                .unwrap_or_default();
            Err(ActionFailure::Panic { message, stack })
        }
    }
}

/// A panic captured while an action ran.
struct PanicCapture {
    message: String,
    backtrace: String,
}

thread_local! {
    /// Set only while an action runs on this thread; the panic hook fills it.
    static CAPTURE: RefCell<Option<PanicCapture>> = const { RefCell::new(None) };
}

static PANIC_HOOK: OnceLock<()> = OnceLock::new();

/// Install a panic hook once that captures the message and stack of a panic
/// raised while an action runs (the hook runs at the panic site, before the
/// stack unwinds, so the trace is the real one), and forwards every other
/// panic to the previously installed hook.
fn install_panic_hook() {
    PANIC_HOOK.get_or_init(|| {
        let previous = panic::take_hook();
        panic::set_hook(Box::new(move |info| {
            let captured = CAPTURE.with(|slot| {
                let mut slot = slot.borrow_mut();
                if slot.is_some() {
                    return false;
                }
                *slot = Some(PanicCapture {
                    message: panic_info_message(info),
                    backtrace: std::backtrace::Backtrace::force_capture().to_string(),
                });
                true
            });
            if !captured {
                previous(info);
            }
        }));
    });
}

/// The message of a panic from the hook's info (message plus location).
fn panic_info_message(info: &panic::PanicHookInfo<'_>) -> String {
    let message = payload_message(info.payload());
    match info.location() {
        Some(location) => format!(
            "{message} at {}:{}:{}",
            location.file(),
            location.line(),
            location.column()
        ),
        None => message,
    }
}

/// The message of a caught panic payload.
fn panic_message(payload: &(dyn std::any::Any + Send)) -> String {
    payload_message(payload)
}

fn payload_message(payload: &(dyn std::any::Any + Send)) -> String {
    payload
        .downcast_ref::<&str>()
        .map(|text| (*text).to_owned())
        .or_else(|| payload.downcast_ref::<String>().cloned())
        .unwrap_or_else(|| "panic".to_owned())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn registry() -> ActionRegistry {
        let mut registry = ActionRegistry::new();
        registry.register(
            "*",
            "onCheck",
            ActionHandler::new(|_| Ok(ActionResult::default())),
        );
        registry.register(
            "todos",
            "onCheck",
            ActionHandler::new(|_| Ok(ActionResult::default())),
        );
        registry
    }

    #[test]
    fn lookup_prefers_the_exact_registration_and_falls_back_to_the_wildcard() {
        let registry = registry();
        assert!(registry.action("todos", "onCheck").is_some());
        assert!(registry.action("posts", "onCheck").is_some(), "wildcard");
        assert!(registry.action("todos", "onMissing").is_none());
        assert!(registry.action("todos", "").is_none());
    }

    #[test]
    fn registration_replaces_the_previous_handler() {
        let mut registry = ActionRegistry::new();
        registry.register(
            "todos",
            "onSave",
            ActionHandler::new(|_| {
                Ok(ActionResult::default()
                    .data(Map::from_iter([("via".to_owned(), Value::from("first"))])))
            }),
        );
        registry.register(
            "todos",
            "onSave",
            ActionHandler::new(|_| {
                Ok(ActionResult::default()
                    .data(Map::from_iter([("via".to_owned(), Value::from("second"))])))
            }),
        );
        let result = registry
            .action("todos", "onSave")
            .unwrap()
            .call(ActionContext {
                resource: Resource::default(),
                id: String::new(),
                data: Map::new(),
                request: ActionRequest::default(),
            })
            .unwrap();
        assert_eq!(result.data.unwrap()["via"], "second");
    }

    #[test]
    fn permission_lookup_prefers_the_exact_registration() {
        let mut registry = ActionRegistry::new();
        assert_eq!(registry.permission("todos", "onDelete"), None);
        registry.register_permission("*", "onDelete", "global.delete");
        assert_eq!(
            registry.permission("todos", "onDelete"),
            Some("global.delete")
        );
        registry.register_permission("todos", "onDelete", "todos.delete");
        assert_eq!(
            registry.permission("todos", "onDelete"),
            Some("todos.delete")
        );
        assert_eq!(
            registry.permission("posts", "onDelete"),
            Some("global.delete")
        );
        assert_eq!(registry.permission("todos", "onSave"), None);
        assert_eq!(registry.permission("todos", ""), None);
    }

    #[test]
    fn a_panicking_handler_is_caught_with_its_message_and_stack() {
        let handler = ActionHandler::new(|_| panic!("boom"));
        let failure = call_action(
            &handler,
            ActionContext {
                resource: Resource::default(),
                id: "1".to_owned(),
                data: Map::new(),
                request: ActionRequest::default(),
            },
        )
        .unwrap_err();
        match failure {
            ActionFailure::Panic { message, stack } => {
                assert!(message.contains("boom"), "{message}");
                assert!(
                    message.contains("action.rs"),
                    "message has the location: {message}"
                );
                assert!(!stack.trim().is_empty(), "the stack was captured");
            }
            ActionFailure::Handler(message) => panic!("not a panic: {message}"),
        }
    }

    #[test]
    fn a_failing_handler_keeps_its_message() {
        let handler = ActionHandler::new(|_| Err(ActionError::new("device offline")));
        let failure = call_action(
            &handler,
            ActionContext {
                resource: Resource::default(),
                id: "1".to_owned(),
                data: Map::new(),
                request: ActionRequest::default(),
            },
        )
        .unwrap_err();
        assert_eq!(failure, ActionFailure::Handler("device offline".to_owned()));
    }

    #[test]
    fn a_panicking_handler_does_not_break_later_calls() {
        let boom = ActionHandler::new(|_| panic!("boom"));
        let fine = ActionHandler::new(|context| {
            Ok(ActionResult::default()
                .data(Map::from_iter([("id".to_owned(), Value::from(context.id))])))
        });
        for _ in 0..2 {
            assert!(
                call_action(
                    &boom,
                    ActionContext {
                        resource: Resource::default(),
                        id: "1".to_owned(),
                        data: Map::new(),
                        request: ActionRequest::default(),
                    }
                )
                .is_err()
            );
        }
        let result = call_action(
            &fine,
            ActionContext {
                resource: Resource::default(),
                id: "7".to_owned(),
                data: Map::new(),
                request: ActionRequest::default(),
            },
        )
        .unwrap();
        assert_eq!(result.data.unwrap()["id"], "7");
    }
}
