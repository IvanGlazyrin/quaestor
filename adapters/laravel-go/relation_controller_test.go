package laravelgo

import (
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
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_shed (todo_id INTEGER, shed_id INTEGER, amount INTEGER)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
		`INSERT INTO todo_shed (todo_id, shed_id, amount) VALUES (10, 1, 5)`,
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
    sheds:
      type: relation
      relationManager:
        kind: belongsToMany
        relatedTable: sheds
        labelField: name
        valueField: id
        pivotTable: todo_shed
        pivotForeignKey: todo_id
        pivotRelatedKey: shed_id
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
	r := httptest.NewRequest("GET", "/admin/todos/10/sheds", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "North") {
		t.Fatalf("relation index -> %d %s", w.Code, w.Body.String())
	}

	// POST attach
	r = httptest.NewRequest("POST", "/admin/todos/10/sheds", strings.NewReader(`{"attach":["2"]}`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "South") {
		t.Fatalf("attach -> %d %s", w.Code, w.Body.String())
	}

	// DELETE detach
	r = httptest.NewRequest("DELETE", "/admin/todos/10/sheds/2", nil)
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
    sheds:
      type: relation
      relationManager:
        kind: belongsToMany
        relatedTable: missing_sheds
        labelField: name
        valueField: id
        pivotTable: todo_shed
        pivotForeignKey: todo_id
        pivotRelatedKey: shed_id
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

	r := httptest.NewRequest("GET", "/admin/todos/10/sheds", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("relation query error -> %d %s", w.Code, w.Body.String())
	}
}
