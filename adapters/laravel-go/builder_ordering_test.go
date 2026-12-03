package laravelgo

import (
	"strings"
	"testing"
)

func TestNewTableMigrationOrdering(t *testing.T) {
	desired := TableInfo{Name: "sensors", Columns: []DbColumnInfo{
		{Name: "id", DBType: "integer", Primary: true, AutoIncrement: true},
		{Name: "serial", DBType: "varchar", Nullable: false},
	}}
	changes := DiffSchema(TableInfo{}, desired)
	sql := GenerateMigration(DialectPostgres, changes)

	createIdx := strings.Index(sql, "CREATE TABLE")
	addIdx := strings.Index(sql, "ADD COLUMN")
	if createIdx < 0 {
		t.Fatalf("no CREATE TABLE: %s", sql)
	}
	if addIdx >= 0 && addIdx < createIdx {
		t.Fatalf("ADD COLUMN before CREATE TABLE: %s", sql)
	}
	// no duplicate id add
	if strings.Contains(strings.ToLower(sql), `add column "id"`) {
		t.Fatalf("duplicate id column added: %s", sql)
	}
}
