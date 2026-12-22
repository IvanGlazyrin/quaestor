package laravelgo

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRepo implements Repository for tests.
type fakeRepo struct {
	created   map[string]any
	updatedID string
	updated   map[string]any
	updateErr error
	deleted   string
	bulk      []string
	list      []map[string]any
	total     int
}

func (f *fakeRepo) List(ctx context.Context, res *Resource, q ListQuery) ([]map[string]any, int, error) {
	return f.list, f.total, nil
}
func (f *fakeRepo) Find(ctx context.Context, res *Resource, id string) (map[string]any, error) {
	return map[string]any{"id": id, "serial": "SN-1"}, nil
}
func (f *fakeRepo) Create(ctx context.Context, res *Resource, data map[string]any) (any, error) {
	f.created = data
	return 1, nil
}
func (f *fakeRepo) Update(ctx context.Context, res *Resource, id string, data map[string]any) error {
	f.updatedID = id
	f.updated = data
	return f.updateErr
}
func (f *fakeRepo) Delete(ctx context.Context, res *Resource, id string) error {
	f.deleted = id
	return nil
}
func (f *fakeRepo) BulkDelete(ctx context.Context, res *Resource, ids []string) error {
	f.bulk = ids
	return nil
}
func (f *fakeRepo) RelationOptions(ctx context.Context, model, labelField, valueField, search string, limit int) ([]Option, error) {
	if model == "projects" {
		return []Option{{Value: 1, Label: "Alpha"}}, nil
	}
	return nil, nil
}

func newTestAdapter(t *testing.T, repo Repository, perms PermissionChecker) (*Adapter, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(todosYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{Loader: l, Repo: repo, Perms: perms, Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return a, mux
}

func TestUniversalCRUD(t *testing.T) {
	repo := &fakeRepo{list: []map[string]any{{"id": 1, "serial": "SN-1"}}, total: 1}
	_, mux := newTestAdapter(t, repo, nil)

	// GET index
	r := httptest.NewRequest("GET", "/admin/todos", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("index code %d", w.Code)
	}
	var page InertiaPage
	_ = json.Unmarshal(w.Body.Bytes(), &page) // may be HTML shell; check via inertia header
	// re-request as inertia
	r = httptest.NewRequest("GET", "/admin/todos", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("X-Inertia") != "true" {
		t.Fatalf("inertia index %d", w.Code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatalf("page json: %v", err)
	}
	if page.Component != "ResourceIndex" {
		t.Fatalf("component %q", page.Component)
	}
	if page.Props["resource"] == nil || page.Props["records"] == nil {
		t.Fatalf("props missing: %+v", page.Props)
	}

	// GET create
	r = httptest.NewRequest("GET", "/admin/todos/create", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	if page.Component != "ResourceForm" || page.Props["mode"] != "create" {
		t.Fatalf("create page: %+v", page)
	}

	// GET edit
	r = httptest.NewRequest("GET", "/admin/todos/1/edit", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	if page.Component != "ResourceForm" || page.Props["mode"] != "edit" {
		t.Fatalf("edit page: %+v", page)
	}

	// POST create
	body := `{"serial":"SN-9"}`
	r = sameOriginRequest("POST", "/admin/todos", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("create code %d body=%s", w.Code, w.Body.String())
	}
	if repo.created["serial"] != "SN-9" {
		t.Fatalf("created %+v", repo.created)
	}
	if w.Header().Get("Location") != "/admin/todos" {
		t.Fatalf("redirect %q", w.Header().Get("Location"))
	}

	// PUT update
	r = sameOriginRequest("PUT", "/admin/todos/1", strings.NewReader(`{"serial":"SN-2"}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || repo.updatedID != "1" || repo.updated["serial"] != "SN-2" {
		t.Fatalf("update %d %+v", w.Code, repo.updated)
	}

	// DELETE
	r = sameOriginRequest("DELETE", "/admin/todos/1", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || repo.deleted != "1" {
		t.Fatalf("delete %d %q", w.Code, repo.deleted)
	}

	// bulk delete
	r = sameOriginRequest("POST", "/admin/todos/bulk-delete", strings.NewReader(`{"ids":[1,2,3]}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || len(repo.bulk) != 3 {
		t.Fatalf("bulk %d %+v", w.Code, repo.bulk)
	}
}

func TestResourceUpdateMissingRecordReturns404(t *testing.T) {
	repo := &fakeRepo{updateErr: ErrRecordNotFound}
	_, mux := newTestAdapter(t, repo, nil)

	r := sameOriginRequest("PUT", "/admin/todos/999", strings.NewReader(`{"serial":"SN-3"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	if w.Code != http.StatusNotFound {
		t.Fatalf("want 404 for a missing record, got %d body=%s", w.Code, w.Body.String())
	}
}

func TestValidationRejected(t *testing.T) {
	repo := &fakeRepo{}
	_, mux := newTestAdapter(t, repo, nil)
	// serial required -> 422
	r := sameOriginRequest("POST", "/admin/todos", strings.NewReader(`{"location":"x"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", w.Code)
	}
	if repo.created != nil {
		t.Fatal("should not persist invalid data")
	}
}

// A FormValidate hook behaves like an October Rule class: its errors are
// merged into the standard 422 response, it sees the save mode, and a valid
// value is persisted normally.
func TestCustomValidationHookReturns422(t *testing.T) {
	repo := &fakeRepo{}
	a, mux := newTestAdapter(t, repo, nil)
	var modes []string
	a.Hooks.FormValidate("todos", func(res *Resource, data map[string]any, mode string) map[string][]string {
		modes = append(modes, mode)
		if data["serial"] == "DUPLICATE" {
			return map[string][]string{"serial": {"Серийный номер уже занят."}}
		}
		return nil
	})

	submit := func(method, target, body string) *httptest.ResponseRecorder {
		r := sameOriginRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}

	// Invalid value: 422 with the hook message, nothing persisted.
	w := submit("POST", "/admin/todos", `{"serial":"DUPLICATE"}`)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create with duplicate -> %d, want 422 (%s)", w.Code, w.Body.String())
	}
	var resp struct {
		Errors map[string][]string `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Errors["serial"]) != 1 || resp.Errors["serial"][0] != "Серийный номер уже занят." {
		t.Fatalf("hook error missing from 422 body: %#v", resp.Errors)
	}
	if repo.created != nil {
		t.Fatal("invalid data must not be persisted")
	}

	// Valid value: the hook passes and the record is saved.
	w = submit("POST", "/admin/todos", `{"serial":"SN-1"}`)
	if w.Code != http.StatusSeeOther || repo.created["serial"] != "SN-1" {
		t.Fatalf("create with valid serial -> %d %+v", w.Code, repo.created)
	}

	// Updates run the same hook with mode=update.
	w = submit("PUT", "/admin/todos/1", `{"serial":"DUPLICATE"}`)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("update with duplicate -> %d, want 422", w.Code)
	}
	w = submit("PUT", "/admin/todos/1", `{"serial":"SN-2"}`)
	if w.Code != http.StatusSeeOther || repo.updated["serial"] != "SN-2" {
		t.Fatalf("update with valid serial -> %d %+v", w.Code, repo.updated)
	}

	want := []string{"create", "create", "update", "update"}
	if len(modes) != len(want) {
		t.Fatalf("hook modes = %v, want %v", modes, want)
	}
	for i := range want {
		if modes[i] != want[i] {
			t.Fatalf("hook modes = %v, want %v", modes, want)
		}
	}
}

// A panicking validation hook (third-party code) answers 500 and persists
// nothing; blank messages from a hook do not produce an empty 422.
func TestValidationHookPanicAndBlankMessages(t *testing.T) {
	repo := &fakeRepo{}
	a, mux := newTestAdapter(t, repo, nil)
	submit := func() *httptest.ResponseRecorder {
		r := sameOriginRequest("POST", "/admin/todos", strings.NewReader(`{"serial":"SN-1"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}

	// []string{""} is no message: the request proceeds.
	a.Hooks.FormValidate("todos", func(*Resource, map[string]any, string) map[string][]string {
		return map[string][]string{"serial": {""}}
	})
	if w := submit(); w.Code != http.StatusSeeOther {
		t.Fatalf("blank hook message -> %d, want 303 (%s)", w.Code, w.Body.String())
	}

	// A panic is recovered: 500, nothing persisted.
	repo.created = nil
	a.Hooks.FormValidate("todos", func(*Resource, map[string]any, string) map[string][]string {
		panic("boom")
	})
	if w := submit(); w.Code != http.StatusInternalServerError {
		t.Fatalf("panicking hook -> %d, want 500 (%s)", w.Code, w.Body.String())
	}
	if repo.created != nil {
		t.Fatalf("panicking hook persisted data: %+v", repo.created)
	}
}

func TestPermissionsMiddleware(t *testing.T) {
	repo := &fakeRepo{list: nil, total: 0}
	// deny all
	_, mux := newTestAdapter(t, repo, func(r *http.Request, key string) bool { return false })
	r := httptest.NewRequest("GET", "/admin/todos", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("view should be forbidden, got %d", w.Code)
	}

	// allow view key only
	_, mux = newTestAdapter(t, repo, func(r *http.Request, key string) bool {
		return key == "todos.todos.view"
	})
	r = httptest.NewRequest("GET", "/admin/todos", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("view should pass, got %d", w.Code)
	}
	// manage forbidden
	r = sameOriginRequest("POST", "/admin/todos", strings.NewReader(`{"serial":"x"}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("manage should be forbidden, got %d", w.Code)
	}
}

// RegisterRoutes hands the adapter's loader to the SQL repository so related
// rows (preloads) can be JSON-decoded.
func TestRegisterRoutesWiresLoaderIntoRepository(t *testing.T) {
	repo := NewSQLRepository(nil, DialectMySQL)
	a := &Adapter{Loader: NewSchemaLoader(t.TempDir(), false), Repo: repo, Env: "local"}
	a.RegisterRoutes(http.NewServeMux())
	if repo.Schemas != a.Loader {
		t.Fatalf("repo.Schemas = %v, want the adapter loader", repo.Schemas)
	}
}

func TestExtendFormAndListHooks(t *testing.T) {
	repo := &fakeRepo{list: nil, total: 0}
	a, mux := newTestAdapter(t, repo, nil)

	a.Hooks.ExtendForm("todos", func(form *FormSchema) {
		form.Fields["extra_field"] = FieldSchema{Type: "text", Label: "Extra"}
	})
	a.Hooks.ExtendList("todos", func(list *ListSchema) {
		list.Columns = append(list.Columns, Column{Name: "extra_col", Label: "Extra Col"})
	})

	// form extended
	r := httptest.NewRequest("GET", "/admin/todos/create", nil)
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	var page InertiaPage
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	res := page.Props["resource"].(map[string]any)
	form := res["form"].(map[string]any)
	fields := form["fields"].(map[string]any)
	if _, ok := fields["extra_field"]; !ok {
		t.Fatalf("ExtendForm did not append field: %+v", fields)
	}

	// list extended
	r = httptest.NewRequest("GET", "/admin/todos", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	res = page.Props["resource"].(map[string]any)
	list := res["list"].(map[string]any)
	cols := list["columns"].([]any)
	if len(cols) != 5 { // 4 + extra
		t.Fatalf("ExtendList did not append column: %+v", cols)
	}
}

func TestBuilderOnlyInDev(t *testing.T) {
	repo := &fakeRepo{}
	// production -> not registered
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(todosYAML), 0o644)
	l := NewSchemaLoader(dir, false)
	_ = l.Load()
	a := &Adapter{Loader: l, Repo: repo, BaseURL: "/admin", Env: "production",
		Perms: func(*http.Request, string) bool { return true }}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	r := httptest.NewRequest("GET", "/admin/builder", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("builder should not register in production, got %d", w.Code)
	}

	// local -> registered
	a.Env = "local"
	mux = http.NewServeMux()
	a.RegisterRoutes(mux)
	r = httptest.NewRequest("GET", "/admin/builder", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("builder should register in local, got %d", w.Code)
	}
}

func TestResourceIndexRelationOptions(t *testing.T) {
	repo := &fakeRepo{list: []map[string]any{}, total: 0}
	dir := t.TempDir()
	yamlDoc := `resource: todos
table: todos
label: Todos
list:
  columns:
    - { name: id, type: number }
  filters:
    - { name: project_id, label: Project, type: relation, model: projects, labelField: name }
`
	if err := os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(yamlDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{Loader: l, Repo: repo, BaseURL: "/admin", Env: "local"}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)

	r := httptest.NewRequest("GET", "/admin/todos", nil)
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("code %d", w.Code)
	}
	var page InertiaPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	relOpts, ok := page.Props["relationOptions"].(map[string]any)
	if !ok || relOpts["project_id"] == nil {
		t.Fatalf("expected filter relationOptions, got %+v", page.Props["relationOptions"])
	}
}

func TestResourceFormIncludesRelationManagers(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North')`,
		`INSERT INTO todo_tag (todo_id, tag_id) VALUES (7, 1)`,
		`INSERT INTO todos (id, serial, location, is_active) VALUES (7, 'Todo', NULL, 1)`,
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
    name: { type: text }
    tags:
      type: relation
      relationManager:
        kind: belongsToMany
        relatedTable: tags
        labelField: name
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
	mux := http.NewServeMux()
	a := &Adapter{Loader: loader, Repo: NewSQLRepository(db, DialectMySQL), Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	a.RegisterRoutes(mux)

	// GET edit -> relationManagers prop with attached + available data
	r := httptest.NewRequest("GET", "/admin/todos/7/edit", nil)
	r.Header.Set("X-Inertia", "true")
	r.Header.Set("X-Inertia-Version", "1")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"relationManagers"`) || !strings.Contains(w.Body.String(), "North") {
		t.Fatalf("edit props -> %d %s", w.Code, w.Body.String())
	}

	// GET preview -> read-only form also receives relationManagers
	r = httptest.NewRequest("GET", "/admin/todos/7/preview", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"relationManagers"`) {
		t.Fatalf("preview props -> %d %s", w.Code, w.Body.String())
	}
}

func TestUploadAndServeUpload(t *testing.T) {
	uploadDir := t.TempDir()
	a, mux := newTestAdapter(t, &fakeRepo{}, nil)
	a.UploadDir = uploadDir

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("hello quaestor"))
	_ = mw.Close()

	r := sameOriginRequest("POST", "/admin/upload", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("upload %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	urlPath, _ := resp["url"].(string)
	if !strings.HasPrefix(urlPath, "/_quaestor/uploads/") {
		t.Fatalf("unexpected url %q", urlPath)
	}

	// GET uploaded file
	r = httptest.NewRequest("GET", urlPath, nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "hello quaestor" {
		t.Fatalf("serve upload %d %q", w.Code, w.Body.String())
	}

	// Path traversal / missing blocked
	r = httptest.NewRequest("GET", "/_quaestor/uploads/..%2fetc%2fpasswd", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("traversal should be 404, got %d", w.Code)
	}
}
