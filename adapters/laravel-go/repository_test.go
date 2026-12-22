package laravelgo

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLRepositoryUpdateMissingRowReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)

	err := repo.Update(context.Background(), intResource(), "999", map[string]any{"location": "x"})
	if !errors.Is(err, ErrRecordNotFound) {
		t.Fatalf("Update missing row = %v, want ErrRecordNotFound", err)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("ErrRecordNotFound should wrap sql.ErrNoRows, got %v", err)
	}
}

func TestSQLRepositoryUpdateExistingRow(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	res := intResource()

	if _, err := db.Exec(`INSERT INTO todos (serial, location) VALUES ('SN-1', 'a')`); err != nil {
		t.Fatal(err)
	}
	if err := repo.Update(ctx, res, "1", map[string]any{"location": "z"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	rec, err := repo.Find(ctx, res, "1")
	if err != nil {
		t.Fatal(err)
	}
	if rec["location"] != "z" {
		t.Fatalf("location = %v, want z", rec["location"])
	}
	// Re-saving unchanged values must not look like a missing row: MySQL
	// reports zero changed rows for a no-op UPDATE.
	if err := repo.Update(ctx, res, "1", map[string]any{"location": "z"}); err != nil {
		t.Fatalf("idempotent update: %v", err)
	}
}

func TestSQLRepositoryBulkDeleteIsAtomic(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()

	for _, serial := range []string{"a", "b", "c"} {
		if _, err := db.Exec(`INSERT INTO todos (serial) VALUES (?)`, serial); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`CREATE TRIGGER deny_delete BEFORE DELETE ON todos WHEN OLD.id = 2
		BEGIN SELECT RAISE(ABORT, 'deny'); END`); err != nil {
		t.Fatal(err)
	}

	if err := repo.BulkDelete(ctx, intResource(), []string{"1", "2", "3"}); err == nil {
		t.Fatal("expected bulk delete to fail on the trigger")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todos`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("bulk delete was not atomic: %d rows left, want 3", n)
	}
}

func TestSQLRepositoryBulkDeleteSuccess(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()

	for _, serial := range []string{"a", "b"} {
		if _, err := db.Exec(`INSERT INTO todos (serial) VALUES (?)`, serial); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.BulkDelete(ctx, intResource(), []string{"1", "2"}); err != nil {
		t.Fatalf("bulk delete: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todos`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d rows left, want 0", n)
	}
	if err := repo.BulkDelete(ctx, intResource(), nil); err != nil {
		t.Fatalf("empty bulk delete: %v", err)
	}
}

// execAll runs setup statements, failing the test on the first error.
func execAll(t *testing.T, db *sql.DB, stmts ...string) {
	t.Helper()
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

// assertPreloaded checks that the first listed record carries rel as a nested
// row and returns it.
func assertPreloaded(t *testing.T, records []map[string]any, rel string) map[string]any {
	t.Helper()
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	got, ok := records[0][rel].(map[string]any)
	if !ok {
		t.Fatalf("%s relation not preloaded: %#v", rel, records[0])
	}
	return got
}

func TestPreloadRelationsIrregularPlural(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	execAll(t, db,
		`CREATE TABLE categories (id INTEGER PRIMARY KEY, name TEXT)`,
		`INSERT INTO categories (id, name) VALUES (1, 'News')`,
		`ALTER TABLE todos ADD COLUMN category_id INTEGER`,
		`INSERT INTO todos (serial, category_id) VALUES ('a', 1)`,
	)

	// Only a relation column: the schema carries no table, so the preload has
	// to pluralize "category" as "categories" (not "categorys").
	res := intResource()
	res.List.Columns = append(res.List.Columns, Column{Name: "category.name", Relation: "category"})

	records, _, err := repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := assertPreloaded(t, records, "category"); got["name"] != "News" {
		t.Fatalf("category.name = %v, want News", got["name"])
	}
}

func TestPreloadRelationsDeclaredModelTable(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	execAll(t, db,
		`CREATE TABLE people (id INTEGER PRIMARY KEY, name TEXT)`,
		`INSERT INTO people (id, name) VALUES (7, 'Ada')`,
		`ALTER TABLE todos ADD COLUMN person_id INTEGER`,
		`INSERT INTO todos (serial, person_id) VALUES ('a', 7)`,
	)

	// "person" -> "people" cannot be derived by pluralization: the schema
	// relation field's `model` names the related table explicitly.
	res := intResource()
	res.List.Columns = append(res.List.Columns, Column{Name: "person.name", Relation: "person"})
	res.Form.Fields["person"] = FieldSchema{Type: "relation", Relation: "person", Model: "people"}

	records, _, err := repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := assertPreloaded(t, records, "person"); got["name"] != "Ada" {
		t.Fatalf("person.name = %v, want Ada", got["name"])
	}
}

func TestPreloadRelationsLogsMissingRelatedTable(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	var buf bytes.Buffer
	repo.Logger = slog.New(slog.NewTextHandler(&buf, nil))
	ctx := context.Background()
	execAll(t, db,
		`ALTER TABLE todos ADD COLUMN widget_id INTEGER`,
		`INSERT INTO todos (serial, widget_id) VALUES ('a', 7)`,
	)

	// No `widget`/`widgets` table: the preload fails, and the failure must be
	// logged instead of silently leaving the relation column empty.
	res := intResource()
	res.List.Columns = append(res.List.Columns, Column{Name: "widget.name", Relation: "widget"})

	if _, _, err := repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}}); err != nil {
		t.Fatalf("list: %v", err)
	}
	if got := buf.String(); !strings.Contains(got, "widget") {
		t.Fatalf("failed preload was not logged, log = %q", got)
	}
}

// The resource that actually answered the preload query decides the related
// schema: a loaded resource named like the relation but reading another table
// must not be used to decode those rows.
func TestPreloadResolvesSchemaByTableNotRelationName(t *testing.T) {
	db := openTestDB(t)
	execAll(t, db,
		`CREATE TABLE authors (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, blocks JSON)`,
		`INSERT INTO authors (id, name, blocks) VALUES (1, 'Ada', '[{"type":"bio"}]')`,
		`ALTER TABLE todos ADD COLUMN author_id INTEGER`,
		`INSERT INTO todos (id, serial, author_id) VALUES (1, 'T1', 1)`,
	)
	dir := t.TempDir()
	files := map[string]string{
		"authors.yaml": `
resource: authors
table: authors
label: Authors
form:
  fields:
    name:
      type: text
    blocks:
      type: repeater
`,
		// Decoy: same name as the relation, different table.
		"author.yaml": `
resource: author
table: people
label: Author
form:
  fields:
    title:
      type: text
`,
	}
	for name, yaml := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	repo := NewSQLRepository(db, DialectMySQL)
	repo.Schemas = loader
	res := intResource()
	res.List.Columns = append(res.List.Columns, Column{Name: "author.name", Relation: "author"})

	rows, _, err := repo.List(context.Background(), res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	author := assertPreloaded(t, rows, "author")
	if _, ok := author["blocks"].([]any); !ok {
		t.Fatalf("preloaded blocks = %T, want []any (decoded with the authors schema)", author["blocks"])
	}
}
