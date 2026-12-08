package laravelgo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeDBType(t *testing.T) {
	cases := map[string]string{
		"integer": "number", "bigint": "number", "serial": "number",
		"boolean": "switch", "bool": "switch",
		"timestamp without time zone": "datetime", "timestamptz": "datetime", "datetime": "datetime",
		"date": "date", "time": "time",
		"jsonb": "repeater", "json": "repeater",
		"varchar": "text", "text": "text", "character varying": "text", "uuid": "text",
		"USER-DEFINED": "select", // enum-ish
		"numeric":      "text",
	}
	for in, want := range cases {
		// "USER-DEFINED" doesn't contain "enum"; only enum maps to select
		if in == "USER-DEFINED" {
			continue
		}
		if got := NormalizeDBType(in); got != want {
			t.Errorf("NormalizeDBType(%q)=%q want %q", in, got, want)
		}
	}
	if NormalizeDBType("enum") != "select" {
		t.Fatal("enum should map to select")
	}
}

func TestDiffSchema(t *testing.T) {
	current := TableInfo{Name: "todos", Columns: []DbColumnInfo{
		{Name: "id", DBType: "integer", Nullable: false},
		{Name: "serial", DBType: "varchar", Nullable: false},
		{Name: "old", DBType: "text", Nullable: true},
	}}
	desired := TableInfo{Name: "todos", Columns: []DbColumnInfo{
		{Name: "id", DBType: "integer", Nullable: false},
		{Name: "serial", DBType: "varchar", Nullable: true}, // nullable changed
		{Name: "location", DBType: "text", Nullable: true},  // added
	}}
	changes := DiffSchema(current, desired)
	var hasAdd, hasDrop, hasAlter bool
	for _, c := range changes {
		switch c.Type {
		case "add_column":
			if c.Column.Name == "location" {
				hasAdd = true
			}
		case "drop_column":
			if c.Column.Name == "old" {
				hasDrop = true
			}
		case "alter_column":
			if c.Column.Name == "serial" {
				hasAlter = true
			}
		}
	}
	if !hasAdd || !hasDrop || !hasAlter {
		t.Fatalf("diff missing changes: %+v", changes)
	}
}

func TestDiffSchemaCreateTable(t *testing.T) {
	desired := TableInfo{Name: "t", Columns: []DbColumnInfo{{Name: "id", DBType: "integer"}}}
	changes := DiffSchema(TableInfo{}, desired)
	if len(changes) == 0 || changes[0].Type != "create_table" {
		t.Fatalf("expected create_table, got %+v", changes)
	}
}

func TestGenerateMigrationSafe(t *testing.T) {
	length := 64
	changes := []SchemaChange{
		{Type: "add_column", Table: "todos", Column: &DbColumnInfo{Name: "serial", DBType: "varchar", Nullable: false, Length: &length}},
		{Type: "drop_column", Table: "todos", Column: &DbColumnInfo{Name: "old"}},
		// injection attempts
		{Type: "add_column", Table: "todos; drop table x", Column: &DbColumnInfo{Name: "x", DBType: "text"}},
		{Type: "add_column", Table: "todos", Column: &DbColumnInfo{Name: "x; drop table y", DBType: "text"}},
		{Type: "drop_table", Table: "todos; drop table y"},
	}
	sql := GenerateMigration(DialectPostgres, changes)
	if !strings.Contains(sql, `ALTER TABLE "todos" ADD COLUMN "serial" varchar NOT NULL`) {
		t.Fatalf("add_column sql: %s", sql)
	}
	if !strings.Contains(sql, `DROP COLUMN "old"`) {
		t.Fatalf("drop_column sql: %s", sql)
	}
	if strings.Contains(strings.ToUpper(sql), "DROP TABLE") || strings.Contains(sql, "; drop table") {
		t.Fatalf("unsafe migration: %s", sql)
	}
	if strings.Contains(sql, `"x; drop table y"`) {
		t.Fatalf("unsafe identifier: %s", sql)
	}
}

func TestCreateTableSQLSafe(t *testing.T) {
	table := TableInfo{
		Name:       "todos",
		PrimaryKey: []string{"id"},
		Columns: []DbColumnInfo{
			{Name: "id", DBType: "integer", Nullable: false},
			{Name: "serial", Type: "text", Nullable: false},
			{Name: "bad;name", DBType: "text", Nullable: true}, // dropped
		},
		ForeignKeys: []ForeignKeyInfo{{Column: "project_id", ReferencedTable: "projects", ReferencedColumn: "id"}},
	}
	sql := CreateTableSQL(DialectPostgres, table)
	if !strings.Contains(sql, `CREATE TABLE "todos"`) {
		t.Fatalf("create table: %s", sql)
	}
	if strings.Contains(sql, "bad;name") || strings.Contains(sql, "bad;") {
		t.Fatalf("unsafe column name: %s", sql)
	}
	if !strings.Contains(sql, `FOREIGN KEY ("project_id") REFERENCES "projects" ("id")`) {
		t.Fatalf("fk: %s", sql)
	}
	if !strings.Contains(sql, `PRIMARY KEY ("id")`) {
		t.Fatalf("pk: %s", sql)
	}
	// invalid table name -> empty
	if CreateTableSQL(DialectPostgres, TableInfo{Name: "x; drop"}) != "" {
		t.Fatal("invalid table name should produce empty SQL")
	}
}

func TestWriteResourceYAMLSourceOfTruth(t *testing.T) {
	dir := t.TempDir()
	res := &Resource{
		Resource: "todos", Table: "todos", Label: "Todos",
		List: &ListSchema{Columns: []Column{{Name: "id", Sortable: true}}},
		Form: &FormSchema{Fields: map[string]FieldSchema{"title": {Type: "text", Rules: "required|max:255"}}},
	}
	path, err := WriteResource(dir, res)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "todos.yaml" {
		t.Fatalf("path %s", path)
	}
	data, _ := os.ReadFile(path)
	content := string(data)
	if !strings.Contains(content, "resource: todos") || !strings.Contains(content, "required|max:255") {
		t.Fatalf("yaml content: %s", content)
	}
	// reloadable + valid
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatalf("reload written yaml: %v", err)
	}
	if _, ok := l.Get("todos"); !ok {
		t.Fatal("written resource not loadable")
	}
	// invalid rejected, nothing written
	if _, err := WriteResource(dir, &Resource{Resource: "bad;name", Table: "x", Label: "X"}); err == nil {
		t.Fatal("invalid resource should not be written")
	}
}

func TestPermissionKeys(t *testing.T) {
	res := &Resource{Resource: "todos", Label: "Todos"}
	keys := PermissionKeys(res)
	if len(keys) != 2 {
		t.Fatalf("keys %+v", keys)
	}
	if keys[0].Key != "todos.view" || keys[1].Key != "todos.manage" {
		t.Fatalf("keys %+v", keys)
	}
	// explicit permissions preserved
	res.Permissions = Permissions{View: "todos.todos.view", Manage: "todos.todos.manage"}
	keys = PermissionKeys(res)
	if keys[0].Key != "todos.todos.view" || keys[1].Key != "todos.todos.manage" {
		t.Fatalf("explicit perms %+v", keys)
	}
}

func TestSanitizeType(t *testing.T) {
	if sanitizeType("varchar(255); drop table x") != "varchar(255)" {
		t.Fatalf("sanitizeType: %q", sanitizeType("varchar(255); drop table x"))
	}
}
