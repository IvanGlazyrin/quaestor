package laravelgo

import (
	"reflect"
	"testing"
)

// Characterization tests for the write (INSERT/UPDATE) SQL builders. They pin
// the exact SQL text and argument order so unifying the resource and relation
// builders cannot silently change either call site's behavior.

func checkWriteSQL(t *testing.T, label, gotSQL string, gotArgs []any, wantSQL string, wantArgs []any) {
	t.Helper()
	if gotSQL != wantSQL {
		t.Errorf("%s sql:\n got: %q\nwant: %q", label, gotSQL, wantSQL)
	}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Errorf("%s args:\n got: %#v\nwant: %#v", label, gotArgs, wantArgs)
	}
}

func writeTestResource() *Resource {
	return &Resource{
		Resource: "todos",
		Table:    "todos",
		Form: &FormSchema{Fields: map[string]FieldSchema{
			"serial":   {Type: "text"},
			"location": {Type: "text"},
			"id":       {Type: "number"}, // whitelisted by the form, still never written
		}},
	}
}

func TestBuildInsertCharacterization(t *testing.T) {
	res := writeTestResource()
	data := map[string]any{"serial": "SN-1", "location": "x", "evil": "drop", "id": 999}

	sql, args := BuildInsert(res, data, DialectPostgres)
	checkWriteSQL(t, "postgres insert", sql, args,
		`INSERT INTO "todos" ("location", "serial") VALUES ($1, $2)`,
		[]any{"x", "SN-1"})

	sql, args = BuildInsert(res, data, DialectMySQL)
	checkWriteSQL(t, "mysql insert", sql, args,
		"INSERT INTO `todos` (`location`, `serial`) VALUES (?, ?)",
		[]any{"x", "SN-1"})

	// Nothing whitelisted: callers must not run an empty INSERT.
	if sql, args = BuildInsert(res, map[string]any{"evil": 1}, DialectPostgres); sql != "" || args != nil {
		t.Errorf("unsafe-only insert: got %q %#v, want empty", sql, args)
	}
	if sql, args = BuildInsert(res, nil, DialectPostgres); sql != "" || args != nil {
		t.Errorf("nil insert: got %q %#v, want empty", sql, args)
	}
}

func TestBuildUpdateCharacterization(t *testing.T) {
	res := writeTestResource()
	data := map[string]any{"serial": "SN-2", "location": "y", "evil": "x", "id": 1}

	sql, args := BuildUpdate(res, 7, data, DialectPostgres)
	checkWriteSQL(t, "postgres update", sql, args,
		`UPDATE "todos" SET "location" = $1, "serial" = $2 WHERE id = $3`,
		[]any{"y", "SN-2", 7})

	sql, args = BuildUpdate(res, "7", data, DialectMySQL)
	checkWriteSQL(t, "mysql update", sql, args,
		"UPDATE `todos` SET `location` = ?, `serial` = ? WHERE id = ?",
		[]any{"y", "SN-2", "7"})

	if sql, args = BuildUpdate(res, 7, map[string]any{"evil": 1}, DialectPostgres); sql != "" || args != nil {
		t.Errorf("unsafe-only update: got %q %#v, want empty", sql, args)
	}
}

func TestInsertIntoCharacterization(t *testing.T) {
	values := map[string]any{"name": "x", "amount": 3}

	sql, args := insertInto("tags", values, DialectMySQL)
	checkWriteSQL(t, "mysql insertInto", sql, args,
		"INSERT INTO `tags` (`amount`, `name`) VALUES (?, ?)",
		[]any{3, "x"})

	sql, args = insertInto("tags", values, DialectPostgres)
	checkWriteSQL(t, "postgres insertInto", sql, args,
		`INSERT INTO "tags" ("amount", "name") VALUES ($1, $2)`,
		[]any{3, "x"})

	// Unlike BuildInsert, the relation builder does not special-case id.
	sql, args = insertInto("tags", map[string]any{"id": 1, "name": "x"}, DialectPostgres)
	checkWriteSQL(t, "insertInto id", sql, args,
		`INSERT INTO "tags" ("id", "name") VALUES ($1, $2)`,
		[]any{1, "x"})

	// Invalid keys are dropped; an empty result means no statement.
	sql, args = insertInto("tags", map[string]any{"name": "x", "bad col": 1, "a.b": 2}, DialectPostgres)
	checkWriteSQL(t, "insertInto invalid keys", sql, args,
		`INSERT INTO "tags" ("name") VALUES ($1)`,
		[]any{"x"})

	// A map whose keys are all invalid identifiers yields no statement. The old
	// helper only checked len(values) and emitted `INSERT INTO "tags" () VALUES ()`;
	// no call site can produce such a map (values are whitelisted first), so the
	// safer empty result is pinned here.
	for _, tc := range []struct {
		label  string
		table  string
		values map[string]any
	}{
		{"invalid table", "tags; DROP TABLE tags", values},
		{"empty values", "tags", map[string]any{}},
		{"nil values", "tags", nil},
		{"all invalid keys", "tags", map[string]any{"bad col": 1}},
	} {
		if sql, args = insertInto(tc.table, tc.values, DialectPostgres); sql != "" || args != nil {
			t.Errorf("%s: got %q %#v, want empty", tc.label, sql, args)
		}
	}
}

func TestUpdateTableCharacterization(t *testing.T) {
	sql, args := updateTable("tags", "5", map[string]any{"name": "x"}, DialectMySQL)
	checkWriteSQL(t, "mysql updateTable", sql, args,
		"UPDATE `tags` SET `name` = ? WHERE id = ?",
		[]any{"x", "5"})

	scope := []updateWhere{
		{Column: "owner_id", Value: 9},
		{Column: "commentable_type", Value: "App\\Todo"},
	}
	sql, args = updateTable("tags", "5", map[string]any{"name": "x"}, DialectPostgres, scope...)
	checkWriteSQL(t, "postgres scoped updateTable", sql, args,
		`UPDATE "tags" SET "name" = $1 WHERE id = $2 AND "owner_id" = $3 AND "commentable_type" = $4`,
		[]any{"x", "5", 9, "App\\Todo"})

	// Invalid scope columns are skipped, not quoted.
	sql, args = updateTable("tags", "5", map[string]any{"name": "x"}, DialectPostgres,
		updateWhere{Column: "bad col", Value: 1}, updateWhere{Column: "owner_id", Value: 9})
	checkWriteSQL(t, "updateTable invalid scope", sql, args,
		`UPDATE "tags" SET "name" = $1 WHERE id = $2 AND "owner_id" = $3`,
		[]any{"x", "5", 9})

	// Placeholder numbering continues across multiple SET columns.
	sql, args = updateTable("tags", "5", map[string]any{"name": "x", "amount": 3}, DialectPostgres)
	checkWriteSQL(t, "updateTable multi-column", sql, args,
		`UPDATE "tags" SET "amount" = $1, "name" = $2 WHERE id = $3`,
		[]any{3, "x", "5"})

	// Same as insertInto: all-invalid keys must not produce `UPDATE tags SET  WHERE ...`.
	for _, tc := range []struct {
		label  string
		table  string
		values map[string]any
	}{
		{"invalid table", "tags; DROP TABLE tags", map[string]any{"name": "x"}},
		{"empty values", "tags", map[string]any{}},
		{"all invalid keys", "tags", map[string]any{"bad col": 1}},
	} {
		if sql, args = updateTable(tc.table, "5", tc.values, DialectPostgres); sql != "" || args != nil {
			t.Errorf("%s: got %q %#v, want empty", tc.label, sql, args)
		}
	}
}
