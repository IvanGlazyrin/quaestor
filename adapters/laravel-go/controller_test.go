package laravelgo

import (
	"context"
	"encoding/json"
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
	return nil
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
	return nil, nil
}

func newTestAdapter(t *testing.T, repo Repository, perms PermissionChecker) (*Adapter, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sensors.yaml"), []byte(sensorsYAML), 0o644); err != nil {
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
	r := httptest.NewRequest("GET", "/admin/sensors", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("index code %d", w.Code)
	}
	var page InertiaPage
	_ = json.Unmarshal(w.Body.Bytes(), &page) // may be HTML shell; check via inertia header
	// re-request as inertia
	r = httptest.NewRequest("GET", "/admin/sensors", nil)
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
	r = httptest.NewRequest("GET", "/admin/sensors/create", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	if page.Component != "ResourceForm" || page.Props["mode"] != "create" {
		t.Fatalf("create page: %+v", page)
	}

	// GET edit
	r = httptest.NewRequest("GET", "/admin/sensors/1/edit", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	if page.Component != "ResourceForm" || page.Props["mode"] != "edit" {
		t.Fatalf("edit page: %+v", page)
	}

	// POST create
	body := `{"serial":"SN-9"}`
	r = httptest.NewRequest("POST", "/admin/sensors", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("create code %d body=%s", w.Code, w.Body.String())
	}
	if repo.created["serial"] != "SN-9" {
		t.Fatalf("created %+v", repo.created)
	}
	if w.Header().Get("Location") != "/admin/sensors" {
		t.Fatalf("redirect %q", w.Header().Get("Location"))
	}

	// PUT update
	r = httptest.NewRequest("PUT", "/admin/sensors/1", strings.NewReader(`{"serial":"SN-2"}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || repo.updatedID != "1" || repo.updated["serial"] != "SN-2" {
		t.Fatalf("update %d %+v", w.Code, repo.updated)
	}

	// DELETE
	r = httptest.NewRequest("DELETE", "/admin/sensors/1", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || repo.deleted != "1" {
		t.Fatalf("delete %d %q", w.Code, repo.deleted)
	}

	// bulk delete
	r = httptest.NewRequest("POST", "/admin/sensors/bulk-delete", strings.NewReader(`{"ids":[1,2,3]}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || len(repo.bulk) != 3 {
		t.Fatalf("bulk %d %+v", w.Code, repo.bulk)
	}
}

func TestValidationRejected(t *testing.T) {
	repo := &fakeRepo{}
	_, mux := newTestAdapter(t, repo, nil)
	// serial required -> 422
	r := httptest.NewRequest("POST", "/admin/sensors", strings.NewReader(`{"location":"x"}`))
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

func TestPermissionsMiddleware(t *testing.T) {
	repo := &fakeRepo{list: nil, total: 0}
	// deny all
	_, mux := newTestAdapter(t, repo, func(r *http.Request, key string) bool { return false })
	r := httptest.NewRequest("GET", "/admin/sensors", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("view should be forbidden, got %d", w.Code)
	}

	// allow view key only
	_, mux = newTestAdapter(t, repo, func(r *http.Request, key string) bool {
		return key == "telemetry.sensors.view"
	})
	r = httptest.NewRequest("GET", "/admin/sensors", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("view should pass, got %d", w.Code)
	}
	// manage forbidden
	r = httptest.NewRequest("POST", "/admin/sensors", strings.NewReader(`{"serial":"x"}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("manage should be forbidden, got %d", w.Code)
	}
}

func TestExtendFormAndListHooks(t *testing.T) {
	repo := &fakeRepo{list: nil, total: 0}
	a, mux := newTestAdapter(t, repo, nil)

	a.Hooks.ExtendForm("sensors", func(form *FormSchema) {
		form.Fields["extra_field"] = FieldSchema{Type: "text", Label: "Extra"}
	})
	a.Hooks.ExtendList("sensors", func(list *ListSchema) {
		list.Columns = append(list.Columns, Column{Name: "extra_col", Label: "Extra Col"})
	})

	// form extended
	r := httptest.NewRequest("GET", "/admin/sensors/create", nil)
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
	r = httptest.NewRequest("GET", "/admin/sensors", nil)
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
	_ = os.WriteFile(filepath.Join(dir, "sensors.yaml"), []byte(sensorsYAML), 0o644)
	l := NewSchemaLoader(dir, false)
	_ = l.Load()
	a := &Adapter{Loader: l, Repo: repo, BaseURL: "/admin", Env: "production"}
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
