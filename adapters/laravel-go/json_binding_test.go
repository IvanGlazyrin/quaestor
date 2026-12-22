package laravelgo

import (
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"testing"

	_ "modernc.org/sqlite" // test-only pure-Go SQL driver, as in integration_test.go
)

// repeaterResource declares the structured fields the Builder creates
// JSON/JSONB columns for: a repeater and a nested form.
func repeaterResource() *Resource {
	return &Resource{
		Resource: "pages",
		Table:    "pages",
		Label:    "Pages",
		List: &ListSchema{Columns: []Column{
			{Name: "id", Sortable: true},
			{Name: "title"},
			{Name: "blocks", Type: "repeater"},
		}},
		Form: &FormSchema{Fields: map[string]FieldSchema{
			"title": {Type: "text"},
			"blocks": {Type: "repeater", Form: map[string]FieldSchema{
				"type": {Type: "text"},
				"text": {Type: "text"},
			}},
			"meta": {Type: "nestedform", Form: map[string]FieldSchema{
				"seo": {Type: "text"},
			}},
		}},
	}
}

func openPagesDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE pages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT,
		blocks JSON,
		meta JSON
	)`); err != nil {
		t.Fatal(err)
	}
	return db
}

// A repeater value is a []any of row objects: database/sql rejects it as a
// binding, so the write builders must send its JSON text instead.
func TestBuildWriteSerializesStructuredValues(t *testing.T) {
	res := repeaterResource()
	blocks := []any{
		map[string]any{"type": "hero", "text": "Hi"},
		map[string]any{"type": "cta", "text": "Go"},
	}
	data := map[string]any{
		"title":  "T",
		"blocks": blocks,
		"meta":   map[string]any{"seo": "x"},
	}
	// Columns are sorted: blocks, meta, title.
	wantJSON := []any{
		`[{"text":"Hi","type":"hero"},{"text":"Go","type":"cta"}]`,
		`{"seo":"x"}`,
		"T",
	}

	_, args := BuildInsert(res, data, DialectPostgres)
	if !reflect.DeepEqual(args, wantJSON) {
		t.Fatalf("insert args:\n got: %#v\nwant: %#v", args, wantJSON)
	}

	_, args = BuildUpdate(res, 7, data, DialectPostgres)
	wantUpdate := append(append([]any{}, wantJSON...), 7)
	if !reflect.DeepEqual(args, wantUpdate) {
		t.Fatalf("update args:\n got: %#v\nwant: %#v", args, wantUpdate)
	}
}

// Scalars (nil included) are bound untouched: only structured values become
// JSON text.
func TestBuildWriteKeepsScalarBindings(t *testing.T) {
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name":   {Type: "text"},
		"active": {Type: "switch"},
		"score":  {Type: "number"},
		"note":   {Type: "text"},
	}}}
	_, args := BuildInsert(res, map[string]any{
		"name": "x", "active": true, "score": 3.5, "note": nil,
	}, DialectMySQL)
	want := []any{true, "x", nil, 3.5} // sorted: active, name, note, score
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args:\n got: %#v\nwant: %#v", args, want)
	}
}

// End-to-end: save a form with a repeater of objects into a sqlite JSON column
// and read it back through Find as the array the repeater widget expects.
func TestIntegrationRepeaterJSONRoundTrip(t *testing.T) {
	db := openPagesDB(t)
	repo := NewSQLRepository(db, DialectMySQL) // sqlite accepts ? + backticks
	ctx := context.Background()
	res := repeaterResource()

	blocks := []any{
		map[string]any{"type": "hero", "text": "Hi"},
		map[string]any{"type": "cta", "text": "Go"},
	}
	id, err := SaveForm(ctx, repo, nil, res, map[string]any{
		"title":  "Landing",
		"blocks": blocks,
		"meta":   map[string]any{"seo": "x"},
	}, SaveCreate, "")
	if err != nil {
		t.Fatalf("save form with repeater: %v", err)
	}

	// The column holds JSON text, not a Go slice.
	var raw string
	if err := db.QueryRow(`SELECT blocks FROM pages WHERE id = ?`, id).Scan(&raw); err != nil {
		t.Fatalf("read raw column: %v", err)
	}
	var stored []any
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		t.Fatalf("stored value is not JSON: %q", raw)
	}

	// Read path: the edit form gets the array back, not a JSON string.
	rec, err := repo.Find(ctx, res, idString(id))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	got, ok := rec["blocks"].([]any)
	if !ok {
		t.Fatalf("blocks = %T %v, want []any", rec["blocks"], rec["blocks"])
	}
	gotJSON, _ := json.Marshal(got)
	wantJSON, _ := json.Marshal(blocks)
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("blocks round trip:\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
	meta, ok := rec["meta"].(map[string]any)
	if !ok || meta["seo"] != "x" {
		t.Fatalf("meta = %T %v, want decoded map", rec["meta"], rec["meta"])
	}

	// The same decoding applies to list rows.
	rows, _, err := repo.List(ctx, res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}})
	if err != nil || len(rows) != 1 {
		t.Fatalf("list: rows=%d err=%v", len(rows), err)
	}
	if _, ok := rows[0]["blocks"].([]any); !ok {
		t.Fatalf("list blocks = %T, want []any", rows[0]["blocks"])
	}
}

// Only structured columns are decoded: text that merely looks like JSON stays
// a string, and invalid JSON is left as stored.
func TestDecodeJSONFieldsOnlyStructuredColumns(t *testing.T) {
	res := repeaterResource()
	rec := map[string]any{
		"title":  `[not a repeater]`,
		"blocks": `[{"type":"hero"}]`,
		"meta":   `{"seo":"x"}`,
	}
	DecodeJSONFields(res, rec)
	if _, ok := rec["blocks"].([]any); !ok {
		t.Fatalf("blocks = %T, want []any", rec["blocks"])
	}
	if _, ok := rec["meta"].(map[string]any); !ok {
		t.Fatalf("meta = %T, want map[string]any", rec["meta"])
	}
	if rec["title"] != `[not a repeater]` {
		t.Fatalf("plain text column decoded: %#v", rec["title"])
	}

	broken := map[string]any{"blocks": `{broken`}
	DecodeJSONFields(res, broken)
	if broken["blocks"] != `{broken` {
		t.Fatalf("invalid JSON must stay as stored, got %#v", broken["blocks"])
	}
}
