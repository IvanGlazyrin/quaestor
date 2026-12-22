package laravelgo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// actionJSON mirrors the action endpoint envelope.
type actionJSON struct {
	OK       bool           `json:"ok"`
	Handler  string         `json:"handler"`
	Data     map[string]any `json:"data"`
	Redirect string         `json:"redirect"`
	Flash    *ActionFlash   `json:"flash"`
	Error    string         `json:"error"`
}

func decodeAction(t *testing.T, w *httptest.ResponseRecorder) actionJSON {
	t.Helper()
	var resp actionJSON
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("action response is not JSON: %v (body=%q)", err, w.Body.String())
	}
	return resp
}

// postAction sends a browser-like action request (same origin + JSON body).
func postAction(t *testing.T, mux *http.ServeMux, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := sameOriginRequest(http.MethodPost, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// A registered action receives the resource, the record id, the posted data
// and the request, and its result becomes the JSON response.
func TestActionDispatchesRegisteredHook(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	var got ActionContext
	a.Hooks.RegisterAction("todos", "onSave", func(ctx ActionContext) (ActionResult, error) {
		got = ctx
		return ActionResult{
			Data:     map[string]any{"serial": "SN-9"},
			Redirect: "/admin/todos",
			Flash:    &ActionFlash{Type: "success", Message: "Saved"},
		}, nil
	})

	w := postAction(t, mux, "/admin/todos/7/actions/onSave", `{"serial":"SN-1","force":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("action -> %d, want 200 (%s)", w.Code, w.Body.String())
	}
	if got.Resource == nil || got.Resource.Resource != "todos" {
		t.Fatalf("context resource = %+v", got.Resource)
	}
	if got.ID != "7" {
		t.Fatalf("context id = %q, want 7", got.ID)
	}
	if got.Data["serial"] != "SN-1" || got.Data["force"] != true {
		t.Fatalf("context data = %+v", got.Data)
	}
	if got.Request == nil || got.Request.Method != http.MethodPost {
		t.Fatalf("context request = %+v", got.Request)
	}

	resp := decodeAction(t, w)
	if !resp.OK || resp.Handler != "onSave" {
		t.Fatalf("response envelope = %+v", resp)
	}
	if resp.Data["serial"] != "SN-9" || resp.Redirect != "/admin/todos" {
		t.Fatalf("response result = %+v", resp)
	}
	if resp.Flash == nil || resp.Flash.Type != "success" || resp.Flash.Message != "Saved" {
		t.Fatalf("response flash = %+v", resp.Flash)
	}
}

// The "*" registration is the fallback for any resource, and an exact
// registration for the same handler name wins over it.
func TestActionWildcardFallbackAndExactPrecedence(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	a.Hooks.RegisterAction("*", "onCheck", func(ActionContext) (ActionResult, error) {
		return ActionResult{Data: map[string]any{"via": "wildcard"}}, nil
	})

	resp := decodeAction(t, postAction(t, mux, "/admin/todos/1/actions/onCheck", `{}`))
	if resp.Data["via"] != "wildcard" {
		t.Fatalf("wildcard not used: %+v", resp)
	}

	a.Hooks.RegisterAction("todos", "onCheck", func(ActionContext) (ActionResult, error) {
		return ActionResult{Data: map[string]any{"via": "exact"}}, nil
	})
	resp = decodeAction(t, postAction(t, mux, "/admin/todos/1/actions/onCheck", `{}`))
	if resp.Data["via"] != "exact" {
		t.Fatalf("exact registration should win over wildcard: %+v", resp)
	}
}

// Action lookup is a unit-level contract too: exact, wildcard, and no match.
func TestHooksActionLookup(t *testing.T) {
	h := NewHooks()
	if _, ok := h.Action("todos", "onSave"); ok {
		t.Fatal("empty registry must not resolve")
	}
	h.RegisterAction("*", "onAny", func(ActionContext) (ActionResult, error) { return ActionResult{}, nil })
	if _, ok := h.Action("todos", "onAny"); !ok {
		t.Fatal("wildcard fallback not resolved")
	}
	if _, ok := h.Action("todos", "onSave"); ok {
		t.Fatal("wildcard must not answer an unregistered name")
	}
	// A zero-value Hooks (not built by NewHooks) registers too.
	zero := &Hooks{}
	zero.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) { return ActionResult{}, nil })
	if _, ok := zero.Action("todos", "onSave"); !ok {
		t.Fatal("zero-value Hooks did not register")
	}
}

func TestActionUnknownHandlerIs404(t *testing.T) {
	_, mux := newTestAdapter(t, &fakeRepo{}, nil)
	w := postAction(t, mux, "/admin/todos/1/actions/onMissing", `{}`)
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown handler -> %d, want 404", w.Code)
	}
	if resp := decodeAction(t, w); resp.OK || resp.Error == "" {
		t.Fatalf("unknown handler body = %+v", resp)
	}
}

// A panicking handler is third-party code: recover it, answer 500 and log the
// panic with its stack trace (never in the response).
func TestActionPanicIsRecovered(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	var logs bytes.Buffer
	a.Logger = slog.New(slog.NewTextHandler(&logs, nil))
	a.Hooks.RegisterAction("todos", "onBoom", func(ActionContext) (ActionResult, error) {
		panic("boom")
	})

	w := postAction(t, mux, "/admin/todos/1/actions/onBoom", `{}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("panicking action -> %d, want 500", w.Code)
	}
	if !strings.Contains(logs.String(), "boom") {
		t.Fatalf("panic not logged: %q", logs.String())
	}
	// debug.Stack() starts with "goroutine N [running]:"; the trace is what
	// locates the failing hook.
	if !strings.Contains(logs.String(), "goroutine") {
		t.Fatalf("panic log has no stack trace: %q", logs.String())
	}
	if strings.Contains(w.Body.String(), "goroutine") {
		t.Fatalf("stack trace leaked into the response: %q", w.Body.String())
	}
}

// http.ErrAbortHandler keeps its special meaning: it aborts the response
// silently instead of becoming a logged 500.
func TestCallActionRepassesAbortHandler(t *testing.T) {
	func() {
		defer func() {
			if rec := recover(); rec != http.ErrAbortHandler {
				t.Fatalf("recovered %v, want http.ErrAbortHandler re-panicked", rec)
			}
		}()
		_, _ = callAction(func(ActionContext) (ActionResult, error) {
			panic(http.ErrAbortHandler)
		}, ActionContext{})
	}()
}

// An error returned by the hook is a 500 (and logged), not a 200.
func TestActionHookErrorIs500(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	a.Hooks.RegisterAction("todos", "onFail", func(ActionContext) (ActionResult, error) {
		return ActionResult{}, errors.New("device offline")
	})
	w := postAction(t, mux, "/admin/todos/1/actions/onFail", `{}`)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("failing action -> %d, want 500", w.Code)
	}
}

const actionPermYAML = `
resource: todos
table: todos
label: Todos
permissions:
  manage: todos.manage
  modelUpdate: todos.update
`

func newActionPermAdapter(t *testing.T, perms PermissionChecker) (*Adapter, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(actionPermYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{Loader: l, Repo: &fakeRepo{}, Perms: perms, Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return a, mux
}

// Actions are mutations of a record: manage AND the October model update
// permission are both required.
func TestActionRequiresManageAndModelUpdate(t *testing.T) {
	register := func(a *Adapter) {
		a.Hooks.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) { return ActionResult{}, nil })
	}

	// manage denied
	a, mux := newActionPermAdapter(t, func(*http.Request, string) bool { return false })
	register(a)
	if w := postAction(t, mux, "/admin/todos/1/actions/onSave", `{}`); w.Code != http.StatusForbidden {
		t.Fatalf("denied manage -> %d, want 403", w.Code)
	}

	// manage granted, model update denied
	a, mux = newActionPermAdapter(t, func(_ *http.Request, key string) bool { return key == "todos.manage" })
	register(a)
	if w := postAction(t, mux, "/admin/todos/1/actions/onSave", `{}`); w.Code != http.StatusForbidden {
		t.Fatalf("denied modelUpdate -> %d, want 403", w.Code)
	}

	// both granted
	a, mux = newActionPermAdapter(t, func(_ *http.Request, key string) bool {
		return key == "todos.manage" || key == "todos.update"
	})
	register(a)
	if w := postAction(t, mux, "/admin/todos/1/actions/onSave", `{}`); w.Code != http.StatusOK {
		t.Fatalf("granted -> %d, want 200 (%s)", w.Code, w.Body.String())
	}
}

// The action route must not shadow the relation routes that live on
// {resource}/{id}/{relation}. The relation is a real relation-manager backed by
// SQL, so "the relation handled it" (200 + persisted pivot) is distinguishable
// from "the route is missing" (404 with the old 404-fixture).
func TestActionRouteDoesNotShadowRelationRoutes(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	yaml := `
resource: todos
table: todos
label: Todos
form:
  fields:
    tags:
      type: relation
      relationManager:
        kind: belongsToMany
        relatedTable: tags
        labelField: name
        valueField: id
        pivotTable: todo_tag
        pivotForeignKey: todo_id
        pivotRelatedKey: tag_id
`
	if err := os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{Loader: loader, Repo: NewSQLRepository(db, DialectMySQL), Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	called := false
	a.Hooks.RegisterAction("*", "tags", func(ActionContext) (ActionResult, error) {
		called = true
		return ActionResult{}, nil
	})
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)

	// GET {resource}/{id}/{relation} stays RelationIndex and really serves the
	// manager (200 with the available tag), not a 404.
	r := httptest.NewRequest(http.MethodGet, "/admin/todos/10/tags", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "North") {
		t.Fatalf("relation GET -> %d %s", w.Code, w.Body.String())
	}
	if called {
		t.Fatal("relation GET was routed to the action handler")
	}

	// POST {resource}/{id}/{relation} is RelationStore: it attaches and
	// persists the pivot row instead of running the wildcard `tags` action.
	r = sameOriginRequest(http.MethodPost, "/admin/todos/10/tags", strings.NewReader(`{"attach":["1"]}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("relation POST -> %d %s", w.Code, w.Body.String())
	}
	if called {
		t.Fatal("relation POST was routed to the action handler")
	}
	var attached int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todo_tag WHERE todo_id = 10 AND tag_id = 1`).Scan(&attached); err != nil {
		t.Fatal(err)
	}
	if attached != 1 {
		t.Fatalf("relation POST did not persist the attach: %d pivot rows", attached)
	}
}

// The action endpoint only accepts POST: a GET on the same path never reaches
// the hook (the mux answers 405).
func TestActionRouteIsPostOnly(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	called := false
	a.Hooks.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) {
		called = true
		return ActionResult{}, nil
	})
	r := httptest.NewRequest(http.MethodGet, "/admin/todos/1/actions/onSave", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code == http.StatusOK || called {
		t.Fatalf("GET action -> %d (hook called %v), want a non-200 without the hook", w.Code, called)
	}
}

// The action target takes part in the unknown-resource warning.
func TestActionHookTarget(t *testing.T) {
	h := NewHooks()
	h.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) { return ActionResult{}, nil })
	found := false
	for _, name := range h.Targets() {
		if name == "todos" {
			found = true
		}
	}
	if !found {
		t.Fatalf("action hook target missing from Targets: %v", h.Targets())
	}
}

// postActionForm sends a browser form post (url-encoded body, same origin).
func postActionForm(t *testing.T, mux *http.ServeMux, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := sameOriginRequest(http.MethodPost, target, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

// N1: the body was drained before ParseForm, so form-encoded fields were lost.
// An action with a url-encoded body must receive the posted data.
func TestActionAcceptsFormEncodedBody(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	var got map[string]any
	a.Hooks.RegisterAction("todos", "onSave", func(ctx ActionContext) (ActionResult, error) {
		got = ctx.Data
		return ActionResult{}, nil
	})

	w := postActionForm(t, mux, "/admin/todos/7/actions/onSave?from=query", "serial=SN-1&force=true&tag=a&tag=b")
	if w.Code != http.StatusOK {
		t.Fatalf("form action -> %d, want 200 (%s)", w.Code, w.Body.String())
	}
	if got["serial"] != "SN-1" || got["force"] != "true" {
		t.Fatalf("form data lost: %+v", got)
	}
	tags, ok := got["tag"].([]any)
	if !ok || len(tags) != 2 || tags[0] != "a" || tags[1] != "b" {
		t.Fatalf("repeated form field = %#v, want [a b]", got["tag"])
	}
	// ParseForm merged the query string too; the form path keeps that.
	if got["from"] != "query" {
		t.Fatalf("query field lost: %+v", got)
	}
}

// findErrorRepo overrides the always-successful fake Find.
type findErrorRepo struct {
	*fakeRepo
	err error
}

func (r *findErrorRepo) Find(context.Context, *Resource, string) (map[string]any, error) {
	return nil, r.err
}

// N6: the record id from the URL is checked before the hook: a missing record
// is a 404, a failing lookup a 500, and neither runs the handler.
func TestActionChecksRecordExists(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"not found", ErrRecordNotFound, http.StatusNotFound},
		{"lookup error", errors.New("db down"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a, mux := newTestAdapter(t, &findErrorRepo{fakeRepo: &fakeRepo{}, err: tc.err}, nil)
			called := false
			a.Hooks.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) {
				called = true
				return ActionResult{}, nil
			})
			w := postAction(t, mux, "/admin/todos/404/actions/onSave", `{}`)
			if w.Code != tc.want {
				t.Fatalf("action -> %d, want %d (%s)", w.Code, tc.want, w.Body.String())
			}
			if called {
				t.Fatal("hook ran for a record that does not exist")
			}
		})
	}
}

// N8: a malformed JSON body is a 400 for the action endpoint (it used to turn
// silently into {}) and the hook does not run.
func TestActionRejectsInvalidJSONBody(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	called := false
	a.Hooks.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) {
		called = true
		return ActionResult{}, nil
	})
	w := postAction(t, mux, "/admin/todos/1/actions/onSave", `{"serial": `)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid JSON -> %d, want 400 (%s)", w.Code, w.Body.String())
	}
	if called {
		t.Fatal("hook ran on an invalid body")
	}
	if resp := decodeAction(t, w); resp.OK || resp.Error == "" {
		t.Fatalf("invalid JSON body = %+v, want ok=false with an error", resp)
	}
	// A valid JSON array is not an object either.
	if w := postAction(t, mux, "/admin/todos/1/actions/onSave", `[1,2]`); w.Code != http.StatusBadRequest {
		t.Fatalf("JSON array -> %d, want 400", w.Code)
	}
}

// N8: a body over the limit is a 413, not a truncated parse.
func TestActionRejectsOversizedBody(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	called := false
	a.Hooks.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) {
		called = true
		return ActionResult{}, nil
	})
	big := `{"x":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	w := postAction(t, mux, "/admin/todos/1/actions/onSave", big)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body -> %d, want 413", w.Code)
	}
	if called {
		t.Fatal("hook ran on an oversized body")
	}
}

// N9: the action route is a mutation and stays behind the same-origin guard.
func TestActionRouteRequiresSameOrigin(t *testing.T) {
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	called := false
	a.Hooks.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) {
		called = true
		return ActionResult{}, nil
	})
	for _, origin := range []string{"", "https://evil.example.com"} {
		r := httptest.NewRequest(http.MethodPost, "/admin/todos/1/actions/onSave", strings.NewReader(`{}`))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("origin %q -> %d, want 403", origin, w.Code)
		}
	}
	if called {
		t.Fatal("cross-origin action reached the hook")
	}
}

// N9: registering the same resource+handler again replaces the handler.
func TestActionReregistrationReplacesHandler(t *testing.T) {
	h := NewHooks()
	h.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) {
		return ActionResult{Data: map[string]any{"via": "first"}}, nil
	})
	h.RegisterAction("todos", "onSave", func(ActionContext) (ActionResult, error) {
		return ActionResult{Data: map[string]any{"via": "second"}}, nil
	})
	fn, ok := h.Action("todos", "onSave")
	if !ok {
		t.Fatal("reregistered handler not resolved")
	}
	res, err := fn(ActionContext{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Data["via"] != "second" {
		t.Fatalf("handler = %v, want the last registration", res.Data["via"])
	}
}

// N7: RegisterActionPermission replaces the default modelUpdate check; the
// lookup mirrors Action (exact resource, then "*").
func TestHooksActionPermissionLookup(t *testing.T) {
	h := NewHooks()
	if _, ok := h.ActionPermission("todos", "onDelete"); ok {
		t.Fatal("empty registry must not resolve")
	}
	h.RegisterActionPermission("*", "onDelete", "global.delete")
	if key, ok := h.ActionPermission("todos", "onDelete"); !ok || key != "global.delete" {
		t.Fatalf("wildcard permission = %q %v", key, ok)
	}
	h.RegisterActionPermission("todos", "onDelete", "todos.delete")
	if key, _ := h.ActionPermission("todos", "onDelete"); key != "todos.delete" {
		t.Fatalf("exact permission = %q, want todos.delete", key)
	}
	if key, _ := h.ActionPermission("other", "onDelete"); key != "global.delete" {
		t.Fatalf("wildcard fallback for other resource = %q", key)
	}
	// A permission registration is a hook target too.
	found := false
	for _, name := range h.Targets() {
		if name == "todos" {
			found = true
		}
	}
	if !found {
		t.Fatalf("permission target missing from Targets: %v", h.Targets())
	}
}

// N7: a registered per-action permission replaces modelUpdate - a delete-like
// handler passes with modelDelete and fails without it.
func TestActionPermissionOverride(t *testing.T) {
	register := func(a *Adapter) {
		a.Hooks.RegisterAction("todos", "onDelete", func(ActionContext) (ActionResult, error) { return ActionResult{}, nil })
		a.Hooks.RegisterActionPermission("todos", "onDelete", "todos.delete")
	}

	// manage + modelDelete granted, modelUpdate denied -> allowed.
	a, mux := newActionPermAdapter(t, func(_ *http.Request, key string) bool {
		return key == "todos.manage" || key == "todos.delete"
	})
	register(a)
	if w := postAction(t, mux, "/admin/todos/1/actions/onDelete", `{}`); w.Code != http.StatusOK {
		t.Fatalf("modelDelete granted -> %d, want 200 (%s)", w.Code, w.Body.String())
	}

	// manage + modelUpdate granted, modelDelete denied -> forbidden.
	a, mux = newActionPermAdapter(t, func(_ *http.Request, key string) bool {
		return key == "todos.manage" || key == "todos.update"
	})
	register(a)
	if w := postAction(t, mux, "/admin/todos/1/actions/onDelete", `{}`); w.Code != http.StatusForbidden {
		t.Fatalf("modelDelete denied -> %d, want 403", w.Code)
	}
}
