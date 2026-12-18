package laravelgo

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelationControllerEndpoints(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, amount INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South')`,
		`INSERT INTO todo_tag (todo_id, tag_id, amount) VALUES (10, 1, 5)`,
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
	mux := http.NewServeMux()
	a := &Adapter{Loader: loader, Repo: NewSQLRepository(db, DialectMySQL), Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	a.RegisterRoutes(mux)

	// GET relation data
	r := httptest.NewRequest("GET", "/admin/todos/10/tags", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "North") {
		t.Fatalf("relation index -> %d %s", w.Code, w.Body.String())
	}

	// POST attach
	r = sameOriginRequest("POST", "/admin/todos/10/tags", strings.NewReader(`{"attach":["2"]}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "South") {
		t.Fatalf("attach -> %d %s", w.Code, w.Body.String())
	}

	// DELETE detach
	r = sameOriginRequest("DELETE", "/admin/todos/10/tags/2", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("detach -> %d %s", w.Code, w.Body.String())
	}

	// unknown relation -> 404
	r = httptest.NewRequest("GET", "/admin/todos/10/nope", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatalf("unknown relation -> %d %s", w.Code, w.Body.String())
	}
}

func TestRelationControllerQueryErrorReturns500(t *testing.T) {
	// Relation points at a table that does not exist -> query error must surface as 500.
	db := openTestDB(t)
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
        relatedTable: missing_tags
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
	mux := http.NewServeMux()
	a := &Adapter{Loader: loader, Repo: NewSQLRepository(db, DialectMySQL), Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	a.RegisterRoutes(mux)

	r := httptest.NewRequest("GET", "/admin/todos/10/tags", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("relation query error -> %d %s", w.Code, w.Body.String())
	}
}

// relationTagsMux registers a tags belongsToMany relation under todos/10.
func relationTagsMux(t *testing.T, db *sql.DB) *http.ServeMux {
	t.Helper()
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
	mux := http.NewServeMux()
	a := &Adapter{Loader: loader, Repo: NewSQLRepository(db, DialectMySQL), Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	a.RegisterRoutes(mux)
	return mux
}

func TestRelationControllerAttachIsTransactional(t *testing.T) {
	// A15: the attach loop used to leave earlier ids attached when a later one
	// failed; one request must be all-or-nothing.
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, UNIQUE(todo_id, tag_id))`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South'), (3, 'East')`,
		`INSERT INTO todo_tag (todo_id, tag_id) VALUES (10, 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	mux := relationTagsMux(t, db)
	count := func(query string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// The last id is already attached: its failure must roll back 2 and 3.
	r := sameOriginRequest("POST", "/admin/todos/10/tags", strings.NewReader(`{"attach":["2","3","1"]}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("attach failure -> %d %s, want 400", w.Code, w.Body.String())
	}
	if n := count(`SELECT COUNT(*) FROM todo_tag WHERE todo_id = 10 AND tag_id IN (2, 3)`); n != 0 {
		t.Fatalf("attach was not rolled back: %d partial pivot rows remain", n)
	}
	if n := count(`SELECT COUNT(*) FROM todo_tag WHERE todo_id = 10 AND tag_id = 1`); n != 1 {
		t.Fatalf("pre-existing attachment lost: %d", n)
	}

	// A fully valid request still commits every id.
	r = sameOriginRequest("POST", "/admin/todos/10/tags", strings.NewReader(`{"attach":["2","3"]}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("attach -> %d %s", w.Code, w.Body.String())
	}
	if n := count(`SELECT COUNT(*) FROM todo_tag WHERE todo_id = 10`); n != 3 {
		t.Fatalf("pivot rows after attach = %d, want 3", n)
	}
}

func TestRelationControllerPagingAndSearch(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 250; i++ {
		if _, err := db.Exec(`INSERT INTO tags (id, name) VALUES (?, ?)`, i, fmt.Sprintf("tag-%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	mux := relationTagsMux(t, db)

	type relationResponse struct {
		Attached  []map[string]any `json:"attached"`
		Available []Option         `json:"available"`
	}
	get := func(target string) relationResponse {
		t.Helper()
		r := httptest.NewRequest("GET", target, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d %s", target, w.Code, w.Body.String())
		}
		var out relationResponse
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	if got := get("/admin/todos/10/tags"); len(got.Available) != defaultRelationLimit {
		t.Fatalf("default available = %d, want %d", len(got.Available), defaultRelationLimit)
	}
	if got := get("/admin/todos/10/tags?perPage=5"); len(got.Available) != 5 {
		t.Fatalf("perPage=5 -> %d rows", len(got.Available))
	}
	if got := get("/admin/todos/10/tags?perPage=5&page=2"); len(got.Available) != 5 || toString(got.Available[0].Value) != "6" {
		t.Fatalf("page 2 -> %d rows, first=%v", len(got.Available), got.Available[0].Value)
	}
	if got := get("/admin/todos/10/tags?perPage=10000"); len(got.Available) != maxRelationLimit {
		t.Fatalf("perPage above the cap -> %d rows, want %d", len(got.Available), maxRelationLimit)
	}
	if got := get("/admin/todos/10/tags?q=tag-07"); len(got.Available) != 10 {
		t.Fatalf("q=tag-07 -> %d rows, want 10", len(got.Available))
	}

	// Attached rows are paged too.
	for i := 1; i <= 60; i++ {
		if _, err := db.Exec(`INSERT INTO todo_tag (todo_id, tag_id) VALUES (10, ?)`, i); err != nil {
			t.Fatal(err)
		}
	}
	if got := get("/admin/todos/10/tags"); len(got.Attached) != defaultRelationLimit {
		t.Fatalf("default attached = %d, want %d", len(got.Attached), defaultRelationLimit)
	}
	if got := get("/admin/todos/10/tags?perPage=100"); len(got.Attached) != 60 {
		t.Fatalf("attached perPage=100 -> %d rows, want 60", len(got.Attached))
	}
}

func TestRelationPageParsing(t *testing.T) {
	cases := []struct {
		target string
		limit  int
		offset int
		search string
	}{
		{"/x", defaultRelationLimit, 0, ""},
		{"/x?perPage=10&page=3", 10, 20, ""},
		{"/x?perPage=-1&page=-2", defaultRelationLimit, 0, ""},
		{"/x?perPage=abc&page=xyz", defaultRelationLimit, 0, ""},
		{"/x?q=%20beta%20", defaultRelationLimit, 0, "beta"},
		{"/x?search=gamma", defaultRelationLimit, 0, "gamma"},
		{"/x?q=one&search=two", defaultRelationLimit, 0, "one"},
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", tc.target, nil)
		limit, offset, search := relationPage(r)
		if limit != tc.limit || offset != tc.offset || search != tc.search {
			t.Fatalf("%s -> (%d, %d, %q), want (%d, %d, %q)",
				tc.target, limit, offset, search, tc.limit, tc.offset, tc.search)
		}
	}
}
