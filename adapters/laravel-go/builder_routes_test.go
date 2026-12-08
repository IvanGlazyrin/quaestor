package laravelgo

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newMux() *http.ServeMux { return http.NewServeMux() }

func TestBuilderRoutesDevOnly(t *testing.T) {
	// production: builder API not registered
	mux := newMux()
	a := &Adapter{Loader: NewSchemaLoader(t.TempDir(), false), Repo: &fakeRepo{}, BaseURL: "/admin", Env: "production"}
	a.RegisterRoutes(mux)

	for _, path := range []string{"/admin/builder", "/admin/builder/tables", "/admin/builder/diff"} {
		r := httptest.NewRequest("GET", path, nil)
		if path == "/admin/builder/diff" {
			r = httptest.NewRequest("POST", path, nil)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		// builder route not registered in production; never serve builder data
		if w.Code == 200 {
			t.Fatalf("prod %s -> %d, builder must not be registered", path, w.Code)
		}
	}
	// exact /admin/builder not registered in production -> 404
	r404 := httptest.NewRequest("GET", "/admin/builder", nil)
	w404 := httptest.NewRecorder()
	mux.ServeHTTP(w404, r404)
	if w404.Code != 404 {
		t.Fatalf("prod /admin/builder -> %d, want 404", w404.Code)
	}

	// local: builder API registered
	mux = newMux()
	a.Env = "local"
	a.RegisterRoutes(mux)

	r := httptest.NewRequest("GET", "/admin/builder/tables", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("local tables -> %d", w.Code)
	}

	// diff endpoint
	r = httptest.NewRequest("POST", "/admin/builder/diff", strings.NewReader(
		`{"current":{"name":"t","columns":[{"name":"a","dbType":"text","nullable":true}]},"desired":{"name":"t","columns":[{"name":"a","dbType":"text","nullable":false},{"name":"b","dbType":"integer","nullable":true}]}}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "add_column") {
		t.Fatalf("diff -> %d %s", w.Code, w.Body.String())
	}

	// migration endpoint
	r = httptest.NewRequest("POST", "/admin/builder/migration", strings.NewReader(
		`{"dialect":"postgres","changes":[{"type":"add_column","table":"t","column":{"name":"b","dbType":"integer","nullable":true}}]}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "ADD COLUMN") {
		t.Fatalf("migration -> %d %s", w.Code, w.Body.String())
	}
}

func TestBuilderSaveResourceWritesYAMLOnly(t *testing.T) {
	dir := t.TempDir()
	mux := newMux()
	a := &Adapter{Loader: NewSchemaLoader(dir, true), Repo: &fakeRepo{}, BaseURL: "/admin", Env: "local", ResourceDir: dir}
	a.RegisterRoutes(mux)

	body := `{"resource":"widgets","table":"widgets","label":"Widgets","form":{"fields":{"name":{"type":"text","rules":"required"}}},"list":{"columns":[{"name":"id","sortable":true}]}}`
	r := httptest.NewRequest("POST", "/admin/builder/resource", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("save -> %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "widgets.yaml") || !strings.Contains(w.Body.String(), `"yamlSourceOfTruth":true`) {
		t.Fatalf("save resp: %s", w.Body.String())
	}
	// immediately available as CRUD
	if _, ok := a.Loader.Get("widgets"); !ok {
		t.Fatal("resource not reloaded after save")
	}
}

func TestBuilderApplyRequiresDevAndSQLRepo(t *testing.T) {
	mux := newMux()
	a := &Adapter{Loader: NewSchemaLoader(t.TempDir(), false), Repo: &fakeRepo{}, BaseURL: "/admin", Env: "local"}
	a.RegisterRoutes(mux)
	r := httptest.NewRequest("POST", "/admin/builder/apply", strings.NewReader(`{"changes":[{"type":"add_column","table":"probe","column":{"name":"x","dbType":"TEXT"}}]}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatalf("apply without SQL repo -> %d, want 503", w.Code)
	}
}

func TestBuilderCreateTableApplyAndModel(t *testing.T) {
	db := openTestDB(t)
	mux := newMux()
	a := &Adapter{
		Loader:  NewSchemaLoader(t.TempDir(), true),
		Repo:    NewSQLRepository(db, DialectMySQL),
		Dialect: DialectMySQL,
		BaseURL: "/admin",
		Env:     "local",
	}
	a.RegisterRoutes(mux)

	body := `{"table":{"name":"sensors","columns":[{"name":"serial","dbType":"TEXT","type":"text","nullable":false}]},"apply":true}`
	r := httptest.NewRequest("POST", "/admin/builder/table", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"applied":true`) {
		t.Fatalf("create table -> %d %s", w.Code, w.Body.String())
	}

	var cnt int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sensors`).Scan(&cnt); err != nil {
		t.Fatalf("table sensors not created: %v", err)
	}

	// model stub generation
	r = httptest.NewRequest("POST", "/admin/builder/model", strings.NewReader(`{"resource":"sensors","table":"sensors","label":"Sensors"}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "type Sensors struct") {
		t.Fatalf("model -> %d %s", w.Code, w.Body.String())
	}

	// production blocks model endpoint too (404 or 405 from /{resource}/{id} method mismatch)
	prodMux := newMux()
	a.Env = "production"
	a.RegisterRoutes(prodMux)
	r = httptest.NewRequest("POST", "/admin/builder/model", strings.NewReader(`{"resource":"sensors","table":"sensors","label":"Sensors"}`))
	w = httptest.NewRecorder()
	prodMux.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("prod /model -> %d, want 404 or 405", w.Code)
	}
}
