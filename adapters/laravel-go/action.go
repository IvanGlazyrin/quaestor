package laravelgo

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"
)

// Actions are the universal extension point for October-style `onXxx`
// handlers (onSave, onDelete, onMove, onCheckDevice, ...): the YAML declares a
// `button` field with `attributes.data-request: onSave`, the UI posts it to
// `POST {BaseURL}/{resource}/{id}/actions/{handler}`, and a hook registered
// with Hooks.RegisterAction handles it.

// ActionContext is handed to an action hook.
type ActionContext struct {
	// Resource is the resolved resource (form/list hooks already applied).
	Resource *Resource
	// ID is the record id from the path (`{id}`); the record was found in the
	// repository before the hook ran.
	ID string
	// Data is the decoded request body (JSON object or form fields).
	Data map[string]any
	// Request is the raw HTTP request (headers, query, context).
	Request *http.Request
}

// ActionFlash is a toast message for the UI.
type ActionFlash struct {
	// Type is success|error|info|warning; unknown types are shown as info.
	Type    string `json:"type,omitempty"`
	Message string `json:"message"`
}

// ActionResult tells the UI what to do after the handler ran.
type ActionResult struct {
	// Data is returned to the caller as-is. The UI does not merge it into
	// props: with `data-request-update` it reloads the current page props
	// (router.reload) and the server rebuilds them.
	Data map[string]any `json:"data,omitempty"`
	// Redirect navigates the browser to this URL after the action.
	Redirect string `json:"redirect,omitempty"`
	// Flash shows a toast in the UI.
	Flash *ActionFlash `json:"flash,omitempty"`
}

// ActionFn handles one action. Returning an error answers 500 (and logs);
// a panic is recovered the same way.
type ActionFn func(ActionContext) (ActionResult, error)

// actionResponse is the JSON envelope of the action endpoint.
type actionResponse struct {
	OK      bool   `json:"ok"`
	Handler string `json:"handler"`
	ActionResult
	Error string `json:"error,omitempty"`
}

// actionPanicError wraps a recovered panic and keeps its goroutine stack for
// the server log (it is never sent to the client).
type actionPanicError struct {
	value any
	stack []byte
}

func (e *actionPanicError) Error() string {
	return fmt.Sprintf("action handler panicked: %v", e.value)
}

// Stack returns the recovered stack trace for writeActionError's log entry.
func (e *actionPanicError) Stack() []byte { return e.stack }

// ResourceAction POST {base}/{resource}/{id}/actions/{handler} runs the
// registered action hook for one record.
//
// The route is 4 segments after BaseURL ({id}/actions/{handler}), so it does
// not collide with the relation routes: GET/POST live on
// {resource}/{id}/{relation} (3 segments) and PUT/DELETE on
// {resource}/{id}/{relation}/{relatedId} (4 segments, other methods). Keeping
// the handler out of the body (unlike October's `_handler`) means no CRUD
// handler has to special-case it.
func (a *Adapter) ResourceAction(w http.ResponseWriter, r *http.Request) {
	res, ok := a.resource(w, r)
	if !ok {
		return
	}
	handler := r.PathValue("handler")
	fn, ok := a.hooks().Action(res.Resource, handler)
	if !ok {
		a.writeActionError(w, r, http.StatusNotFound, "unknown action handler", nil)
		return
	}
	// Per-action model permission: RegisterActionPermission overrides the
	// default update check (e.g. a delete-like onDelete handler registers the
	// resource's modelDelete key). The controller-level manage permission is
	// enforced by the route middleware.
	permKey, ok := a.hooks().ActionPermission(res.Resource, handler)
	if !ok {
		permKey = modelPermission(res, "update")
	}
	if !a.can(r, permKey) {
		a.writeActionError(w, r, http.StatusForbidden, "forbidden", nil)
		return
	}
	data, err := readBodyData(r)
	if err != nil {
		status, msg := http.StatusBadRequest, "invalid request body"
		if errors.Is(err, errBodyTooLarge) {
			status, msg = http.StatusRequestEntityTooLarge, "request body too large"
		}
		a.writeActionError(w, r, status, msg, err)
		return
	}
	id := r.PathValue("id")
	// A record action targets one saved record: a missing id is a 404 before
	// the hook runs (CRUDRepository always has Find).
	if a.Repo != nil {
		if _, err := a.Repo.Find(r.Context(), res, id); err != nil {
			if isRecordNotFound(err) {
				a.writeActionError(w, r, http.StatusNotFound, "record not found", err)
			} else {
				a.writeActionError(w, r, http.StatusInternalServerError, "find error", err)
			}
			return
		}
	}
	ctx := ActionContext{
		Resource: res,
		ID:       id,
		Data:     data,
		Request:  r,
	}
	result, err := callAction(fn, ctx)
	if err != nil {
		a.writeActionError(w, r, http.StatusInternalServerError, "action error", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(actionResponse{OK: true, Handler: handler, ActionResult: result})
}

// callAction runs one action hook, converting a panic into an error so the
// transport answers 500 instead of crashing the request. http.ErrAbortHandler
// keeps its special meaning (abort the response silently).
func callAction(fn ActionFn, ctx ActionContext) (result ActionResult, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			err = &actionPanicError{value: rec, stack: debug.Stack()}
		}
	}()
	return fn(ctx)
}

// writeActionError logs the failure and answers with a JSON error body the UI
// can parse. A recovered panic is logged with its stack trace. Like fail, the
// underlying error text is only exposed in local/development.
func (a *Adapter) writeActionError(w http.ResponseWriter, r *http.Request, status int, msg string, err error) {
	attrs := []any{"error", err, "status", status, "method", r.Method, "path", r.URL.Path, "handler", r.PathValue("handler")}
	if res := r.PathValue("resource"); res != "" {
		attrs = append(attrs, "resource", res)
	}
	var stacked interface{ Stack() []byte }
	if errors.As(err, &stacked) {
		attrs = append(attrs, "stack", string(stacked.Stack()))
	}
	if status >= http.StatusInternalServerError {
		a.logger().Error(msg, attrs...)
	} else {
		a.logger().Warn(msg, attrs...)
	}
	detail := msg
	if a.devMode() && err != nil {
		detail += ": " + err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(actionResponse{OK: false, Error: detail})
}
