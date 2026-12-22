package laravelgo

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const relationPermissionsYAML = `
resource: todos
table: todos
label: Todos
permissions:
  view: todos.view
  manage: todos.manage
  modelView: todos.model.view
  modelCreate: todos.model.create
  modelUpdate: todos.model.update
  modelDelete: todos.model.delete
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

// R8: relation mutations are form-level writes and must honour the October
// model* keys in addition to manage - exactly like the resource routes.
func TestRelationMutationsRequireModelPermissions(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(relationPermissionsYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}

	muxWith := func(granted map[string]bool) *http.ServeMux {
		adapter := &Adapter{
			Loader: loader, Repo: NewSQLRepository(db, DialectMySQL), Hooks: NewHooks(),
			BaseURL: "/admin", Env: "local",
			Perms: func(_ *http.Request, key string) bool { return granted[key] },
		}
		mux := http.NewServeMux()
		adapter.RegisterRoutes(mux)
		return mux
	}
	do := func(mux *http.ServeMux, method, target, body string) int {
		var r *http.Request
		if body == "" {
			r = sameOriginRequest(method, target, nil)
		} else {
			r = sameOriginRequest(method, target, strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}

	// manage only: reads keep working, every mutation is forbidden.
	mux := muxWith(map[string]bool{"todos.manage": true})
	if code := do(mux, "GET", "/admin/todos/10/tags", ""); code != http.StatusOK {
		t.Fatalf("GET relation with manage: %d", code)
	}
	if code := do(mux, "POST", "/admin/todos/10/tags", `{"attach":["2"]}`); code != http.StatusForbidden {
		t.Fatalf("POST relation without modelCreate: %d, want 403", code)
	}
	if code := do(mux, "PUT", "/admin/todos/10/tags/1", `{"pivot":{"amount":7}}`); code != http.StatusForbidden {
		t.Fatalf("PUT relation without modelUpdate: %d, want 403", code)
	}
	if code := do(mux, "DELETE", "/admin/todos/10/tags/1", ""); code != http.StatusForbidden {
		t.Fatalf("DELETE relation without modelDelete: %d, want 403", code)
	}

	// model* keys alone do not replace the controller-level manage guard.
	mux = muxWith(map[string]bool{
		"todos.model.create": true, "todos.model.update": true, "todos.model.delete": true,
	})
	if code := do(mux, "POST", "/admin/todos/10/tags", `{"attach":["2"]}`); code != http.StatusForbidden {
		t.Fatalf("POST relation without manage: %d, want 403", code)
	}
	if code := do(mux, "PUT", "/admin/todos/10/tags/1", `{"pivot":{"amount":7}}`); code != http.StatusForbidden {
		t.Fatalf("PUT relation without manage: %d, want 403", code)
	}
	if code := do(mux, "DELETE", "/admin/todos/10/tags/1", ""); code != http.StatusForbidden {
		t.Fatalf("DELETE relation without manage: %d, want 403", code)
	}

	// Granted manage + model*: the same mutations succeed.
	mux = muxWith(map[string]bool{
		"todos.manage": true, "todos.model.create": true,
		"todos.model.update": true, "todos.model.delete": true,
	})
	if code := do(mux, "POST", "/admin/todos/10/tags", `{"attach":["2"]}`); code != http.StatusOK {
		t.Fatalf("POST relation with modelCreate: %d", code)
	}
	if code := do(mux, "PUT", "/admin/todos/10/tags/1", `{"pivot":{"amount":7}}`); code != http.StatusOK {
		t.Fatalf("PUT relation with modelUpdate: %d", code)
	}
	if code := do(mux, "DELETE", "/admin/todos/10/tags/1", ""); code != http.StatusOK {
		t.Fatalf("DELETE relation with modelDelete: %d", code)
	}
}
