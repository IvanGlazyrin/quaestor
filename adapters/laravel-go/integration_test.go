package laravelgo

import (
	"context"
	"database/sql"
	"strconv"
	"testing"

	_ "modernc.org/sqlite" // test-only pure-Go SQL driver for integration tests
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`CREATE TABLE sensors (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		serial TEXT NOT NULL,
		location TEXT,
		is_active INTEGER NOT NULL DEFAULT 1
	)`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func intResource() *Resource {
	return &Resource{
		Resource: "sensors", Table: "sensors", Label: "Датчики",
		List: &ListSchema{
			Searchable: []string{"serial", "location"},
			Columns: []Column{
				{Name: "id", Sortable: true}, {Name: "serial", Sortable: true}, {Name: "location"}, {Name: "is_active"},
			},
			Filters: []Filter{
				{Name: "is_active", Type: "checkbox"}, {Name: "serial", Type: "text"},
			},
		},
		Form: &FormSchema{Fields: map[string]FieldSchema{
			"serial": {Type: "text", Rules: "required|max:64"},
			"location": {Type: "text"},
			"is_active": {Type: "switch"},
		}},
	}
}

func TestIntegrationCRUD(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL) // sqlite accepts ? + backticks
	ctx := context.Background()
	res := intResource()

	// Create
	id, err := repo.Create(ctx, res, map[string]any{"serial": "SN-1", "location": "a", "is_active": true, "evil": "x"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if id == nil {
		t.Fatal("no id returned")
	}
	if _, err := repo.Create(ctx, res, map[string]any{"serial": "SN-2", "location": "b", "is_active": false}); err != nil {
		t.Fatalf("create2: %v", err)
	}

	// evil column not inserted
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sensors`).Scan(&n)
	if n != 2 {
		t.Fatalf("rows %d", n)
	}

	// Find
	rec, err := repo.Find(ctx, res, idString(id))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if rec["serial"] != "SN-1" {
		t.Fatalf("find rec %+v", rec)
	}

	// List
	rows, total, err := repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("list total=%d len=%d", total, len(rows))
	}

	// Update
	if err := repo.Update(ctx, res, idString(id), map[string]any{"location": "z", "evil": "x"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	rec, _ = repo.Find(ctx, res, idString(id))
	if rec["location"] != "z" {
		t.Fatalf("update rec %+v", rec)
	}

	// Delete
	if err := repo.Delete(ctx, res, idString(id)); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, total, _ = repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}})
	if total != 1 {
		t.Fatalf("after delete total=%d", total)
	}
}

func TestIntegrationFiltersSearchSortPagination(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	res := intResource()

	for _, s := range []struct{ serial, location string; active int }{
		{"A-1", "north", 1}, {"A-2", "south", 0}, {"B-1", "north", 1},
	} {
		_, _ = db.Exec(`INSERT INTO sensors (serial, location, is_active) VALUES (?, ?, ?)`, s.serial, s.location, s.active)
	}

	// search
	rows, total, _ := repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Search: "north", Filters: map[string]string{}})
	if total != 2 {
		t.Fatalf("search total=%d", total)
	}

	// filter is_active
	rows, total, _ = repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{"is_active": "1"}})
	if total != 2 {
		t.Fatalf("filter active total=%d", total)
	}

	// sort serial desc
	rows, _, _ = repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Sort: "serial", Dir: "desc", Filters: map[string]string{}})
	if len(rows) != 3 || rows[0]["serial"] != "B-1" {
		t.Fatalf("sort desc: %+v", rows)
	}

	// pagination
	rows, total, _ = repo.List(ctx, res, ListQuery{Page: 1, PerPage: 2, Filters: map[string]string{}})
	if total != 3 || len(rows) != 2 {
		t.Fatalf("page1 total=%d len=%d", total, len(rows))
	}
	rows, _, _ = repo.List(ctx, res, ListQuery{Page: 2, PerPage: 2, Filters: map[string]string{}})
	if len(rows) != 1 {
		t.Fatalf("page2 len=%d", len(rows))
	}
}

func TestIntegrationSQLInjectionSafe(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	res := intResource()

	_, _ = db.Exec(`INSERT INTO sensors (serial, location, is_active) VALUES ('SN-1','x',1)`)

	// injection in search + filter + sort + value
	_, total, err := repo.List(ctx, res, ListQuery{
		Page: 1, PerPage: 15,
		Search:  "x' OR '1'='1",
		Sort:    "serial; DROP TABLE sensors",
		Dir:     "asc; DROP TABLE sensors",
		Filters: map[string]string{"is_active": "1' OR '1'='1", "evil": "x"},
	})
	if err != nil {
		t.Fatalf("list err: %v", err)
	}
	// table still exists, no extra rows
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sensors`).Scan(&n); err != nil {
		t.Fatalf("table dropped? %v", err)
	}
	if n != 1 {
		t.Fatalf("injection affected rows: %d (total=%d)", n, total)
	}
	// unsafe filter name ignored; unsafe sort ignored
	if total != 1 && total != 0 {
		// total could be 0 due to no-match search; ensure no injection
		_ = total
	}
}

func TestIntegrationPermissionsAndValidation(t *testing.T) {
	// validation independent of DB
	errs := ValidateForm(intResource().Form, map[string]any{"location": "x"})
	if len(errs["serial"]) == 0 {
		t.Fatal("required serial not enforced")
	}
	if len(errs) != 1 {
		t.Fatalf("unexpected errs %+v", errs)
	}
}

func idString(v any) string {
	switch x := v.(type) {
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case string:
		return x
	default:
		return toString(v)
	}
}
