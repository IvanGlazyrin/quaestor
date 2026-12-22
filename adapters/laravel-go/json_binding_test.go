package laravelgo

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	_ "modernc.org/sqlite" // test-only pure-Go SQL driver, as in integration_test.go
)

// status is a named scalar: reflect.Kind is string, so database/sql can bind it
// directly and it must not be JSON-quoted.
type status string

// blob is a named byte slice: reflect.Kind is a slice of uint8, so database/sql
// binds it as a blob. Matching only the exact []byte type would JSON-marshal it
// to a base64 string instead.
type blob []byte

// repeaterResource declares the structured fields the Builder creates
// JSON/JSONB columns for: a repeater and a nested form in the form, plus a
// repeater that exists only as a list column (list columns decode on their
// own, without a matching form field).
func repeaterResource() *Resource {
	return &Resource{
		Resource: "pages",
		Table:    "pages",
		Label:    "Pages",
		List: &ListSchema{Columns: []Column{
			{Name: "id", Sortable: true},
			{Name: "title"},
			{Name: "blocks", Type: "repeater"},
			{Name: "list_only", Type: "repeater"},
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

// driver.Valuer implementations (sql.NullString...), pointers (*time.Time) and
// named scalar types are values database/sql handles itself: it calls Value()
// and dereferences pointers. JSON-marshaling them would store the wrapper
// struct or a quoted string instead of the column value.
func TestBuildWriteKeepsDriverValues(t *testing.T) {
	res := &Resource{Resource: "events", Table: "events", Form: &FormSchema{Fields: map[string]FieldSchema{
		"note":  {Type: "text"},
		"at":    {Type: "datetime"},
		"flag":  {Type: "switch"},
		"state": {Type: "select"},
		"tags":  {Type: "taglist"},
	}}}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	note := sql.NullString{String: "hello", Valid: true}
	flag := sql.NullBool{Bool: true, Valid: true}
	_, args := BuildInsert(res, map[string]any{
		"at":    &at,
		"flag":  flag,
		"note":  note,
		"state": status("active"),
		"tags":  []string{"a", "b"},
	}, DialectPostgres)
	// Sorted columns: at, flag, note, state, tags. Only the slice is JSON text.
	want := []any{&at, flag, note, status("active"), `["a","b"]`}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args:\n got: %#v\nwant: %#v", args, want)
	}
}

// Pointers to maps/slices are not bindings database/sql accepts: it
// dereferences pointers only down to scalar kinds, so a *[]string or *map
// still reaches the driver as an unsupported type. The write path resolves the
// pointers itself and JSON-encodes the pointee, while pointers to scalars and
// pointer-receiver driver.Valuers stay untouched.
func TestBuildWriteResolvesStructuredPointers(t *testing.T) {
	res := &Resource{Resource: "docs", Table: "docs", Form: &FormSchema{Fields: map[string]FieldSchema{
		"ids":  {Type: "taglist"},
		"meta": {Type: "nestedform"},
		"note": {Type: "text"},
		"raw":  {Type: "text"},
	}}}
	ids := []string{"a", "b"}
	meta := map[string]any{"seo": "x"}
	note := status("hi")
	raw := blob{0x00, 0x01, 0xff}
	_, args := BuildInsert(res, map[string]any{
		"ids": &ids, "meta": &meta, "note": &note, "raw": raw,
	}, DialectPostgres)
	// Sorted columns: ids, meta, note, raw.
	want := []any{`["a","b"]`, `{"seo":"x"}`, &note, raw}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args:\n got: %#v\nwant: %#v", args, want)
	}

	var nilIDs *[]string
	_, args = BuildInsert(res, map[string]any{"ids": nilIDs}, DialectPostgres)
	if len(args) != 1 || args[0] != nil {
		t.Fatalf("nil pointer to slice = %#v, want a single nil binding", args)
	}
}

// End-to-end proof that the driver accepts a pointer-to-slice and a named byte
// slice: the first was an "unsupported type" error, the second was stored as
// base64 JSON text instead of raw bytes.
func TestIntegrationStructuredPointerAndBlobBinding(t *testing.T) {
	db := openPagesDB(t)
	if _, err := db.Exec(`ALTER TABLE pages ADD COLUMN raw BLOB`); err != nil {
		t.Fatal(err)
	}
	repo := NewSQLRepository(db, DialectMySQL)
	res := repeaterResource()
	res.Form.Fields["raw"] = FieldSchema{Type: "text"}
	ids := []string{"a", "b"}
	raw := blob{0x00, 0x01, 0xff}
	id, err := SaveForm(context.Background(), repo, nil, res, map[string]any{
		"title": "T", "blocks": &ids, "raw": raw,
	}, SaveCreate, "")
	if err != nil {
		t.Fatalf("save pointer-to-slice / named blob: %v", err)
	}
	var gotRaw []byte
	if err := db.QueryRow(`SELECT raw FROM pages WHERE id = ?`, id).Scan(&gotRaw); err != nil || !bytes.Equal(gotRaw, raw) {
		t.Fatalf("raw = %v err=%v, want %v", gotRaw, err, []byte(raw))
	}
	var blocks string
	if err := db.QueryRow(`SELECT blocks FROM pages WHERE id = ?`, id).Scan(&blocks); err != nil {
		t.Fatal(err)
	}
	var decoded []string
	if err := json.Unmarshal([]byte(blocks), &decoded); err != nil || len(decoded) != 2 {
		t.Fatalf("blocks = %q err=%v, want a JSON array", blocks, err)
	}
}

// A driver.Valuer survives the whole database/sql path: the driver stores the
// Value() result, not a JSON rendering of the wrapper.
func TestIntegrationDriverValuerBinding(t *testing.T) {
	db := openTestDB(t)
	repo := NewSQLRepository(db, DialectMySQL)
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"serial":   {Type: "text"},
		"location": {Type: "text"},
	}}}
	id, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
		"serial":   "S",
		"location": sql.NullString{String: "here", Valid: true},
	}, SaveCreate, "")
	if err != nil {
		t.Fatalf("save with a driver.Valuer: %v", err)
	}
	var location string
	if err := db.QueryRow(`SELECT location FROM todos WHERE id = ?`, id).Scan(&location); err != nil || location != "here" {
		t.Fatalf("location=%q err=%v, want here", location, err)
	}
}

// Array-valued widgets store arrays: the UI widgets for taglist,
// checkboxlist/balloon-selector and multiple fileupload are typed
// WidgetProps<string[]> (or build a string[] internally), and the write path
// JSON-encodes any array. The read path must decode them too, or the widget
// receives one JSON string instead of the list.
func TestDecodeJSONFieldsArrayWidgets(t *testing.T) {
	res := &Resource{Resource: "posts", Table: "posts", Form: &FormSchema{Fields: map[string]FieldSchema{
		"tags":  {Type: "taglist"},
		"roles": {Type: "checkboxlist"},
		"files": {Type: "fileupload", Mode: "multiple"},
		"one":   {Type: "fileupload"},
	}}}
	rec := map[string]any{
		"tags":  `["a","b"]`,
		"roles": `["admin"]`,
		"files": `["/x.pdf","/y.pdf"]`,
		"one":   `"/z.pdf"`,
	}
	DecodeJSONFields(res, rec)
	if got, ok := rec["tags"].([]any); !ok || len(got) != 2 {
		t.Fatalf("tags = %T %v, want []any of 2", rec["tags"], rec["tags"])
	}
	if got, ok := rec["roles"].([]any); !ok || len(got) != 1 {
		t.Fatalf("roles = %T %v, want []any of 1", rec["roles"], rec["roles"])
	}
	if got, ok := rec["files"].([]any); !ok || len(got) != 2 {
		t.Fatalf("files = %T %v, want []any of 2", rec["files"], rec["files"])
	}
	// A single fileupload is a scalar path: it stays a string.
	if rec["one"] != `"/z.pdf"` {
		t.Fatalf("single fileupload decoded: %#v", rec["one"])
	}
}

// End-to-end: save a form with array widgets into sqlite and read the arrays
// back through Find.
func TestIntegrationArrayWidgetRoundTrip(t *testing.T) {
	db := openPagesDB(t)
	if _, err := db.Exec(`ALTER TABLE pages ADD COLUMN tags JSON`); err != nil {
		t.Fatal(err)
	}
	repo := NewSQLRepository(db, DialectMySQL)
	res := repeaterResource()
	res.Form.Fields["tags"] = FieldSchema{Type: "taglist"}
	ctx := context.Background()
	id, err := SaveForm(ctx, repo, NewHooks(), res, map[string]any{
		"title": "T",
		"tags":  []any{"a", "b"},
	}, SaveCreate, "")
	if err != nil {
		t.Fatalf("save tags: %v", err)
	}
	rec, err := repo.Find(ctx, res, idString(id))
	if err != nil {
		t.Fatalf("find: %v", err)
	}
	if got, ok := rec["tags"].([]any); !ok || len(got) != 2 {
		t.Fatalf("tags round trip = %T %v, want []any of 2", rec["tags"], rec["tags"])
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
// a string, and invalid JSON is left as stored. The title value is *valid*
// JSON on purpose - an invalid string would stay untouched even without the
// column-type filter and the test would pin nothing.
func TestDecodeJSONFieldsOnlyStructuredColumns(t *testing.T) {
	res := repeaterResource()
	rec := map[string]any{
		"title":     `[1,2]`,
		"blocks":    `[{"type":"hero"}]`,
		"meta":      `{"seo":"x"}`,
		"list_only": `[{"a":1}]`,
	}
	DecodeJSONFields(res, rec)
	if _, ok := rec["blocks"].([]any); !ok {
		t.Fatalf("blocks = %T, want []any", rec["blocks"])
	}
	if _, ok := rec["meta"].(map[string]any); !ok {
		t.Fatalf("meta = %T, want map[string]any", rec["meta"])
	}
	// A repeater declared only as a list column decodes too.
	if _, ok := rec["list_only"].([]any); !ok {
		t.Fatalf("list_only = %T, want []any (list-column branch)", rec["list_only"])
	}
	if rec["title"] != `[1,2]` {
		t.Fatalf("plain text column decoded: %#v", rec["title"])
	}

	broken := map[string]any{"blocks": `{broken`}
	DecodeJSONFields(res, broken)
	if broken["blocks"] != `{broken` {
		t.Fatalf("invalid JSON must stay as stored, got %#v", broken["blocks"])
	}
}

// A relation field with multiple: true hands back string[] (the relation widget
// renders badges), so its column is JSON text like the other array widgets; a
// single relation is a scalar id and must stay untouched.
func TestRelationMultipleStoresJSON(t *testing.T) {
	res := &Resource{Resource: "posts", Table: "posts", Form: &FormSchema{Fields: map[string]FieldSchema{
		"tags":  {Type: "relation", Multiple: true, Relation: "tags"},
		"owner": {Type: "relation", Relation: "owner"},
	}}}
	rec := map[string]any{"tags": `["1","2"]`, "owner": `1`}
	DecodeJSONFields(res, rec)
	if got, ok := rec["tags"].([]any); !ok || len(got) != 2 {
		t.Fatalf("multiple relation = %T %v, want []any of 2", rec["tags"], rec["tags"])
	}
	if rec["owner"] != `1` {
		t.Fatalf("single relation decoded as JSON: %#v", rec["owner"])
	}
}

// End-to-end round trip of a multiple relation: the widget's array is saved as
// JSON text and comes back as an array, while a single relation stays a scalar.
func TestIntegrationRelationMultipleRoundTrip(t *testing.T) {
	db := openTestDB(t)
	execAll(t, db,
		`ALTER TABLE todos ADD COLUMN tags JSON`,
		`ALTER TABLE todos ADD COLUMN owner TEXT`,
	)
	repo := NewSQLRepository(db, DialectMySQL)
	res := intResource()
	res.Form.Fields["tags"] = FieldSchema{Type: "relation", Multiple: true, Relation: "tags"}
	res.Form.Fields["owner"] = FieldSchema{Type: "relation", Relation: "owner"}
	ctx := context.Background()
	id, err := SaveForm(ctx, repo, nil, res, map[string]any{
		"serial": "S", "tags": []any{"1", "2"}, "owner": "7",
	}, SaveCreate, "")
	if err != nil {
		t.Fatalf("save multiple relation: %v", err)
	}
	rec, err := repo.Find(ctx, res, idString(id))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := rec["tags"].([]any); !ok || len(got) != 2 {
		t.Fatalf("tags round trip = %T %v, want []any of 2", rec["tags"], rec["tags"])
	}
	if toString(rec["owner"]) != "7" {
		t.Fatalf("owner = %#v, want scalar 7", rec["owner"])
	}
}
