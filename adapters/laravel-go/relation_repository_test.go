package laravelgo

import (
	"context"
	"testing"
)

func relationTestDB(t *testing.T) *SQLRepository {
	t.Helper()
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, is_active INTEGER DEFAULT 1)`,
		`CREATE TABLE todo_shed (todo_id INTEGER, shed_id INTEGER, amount INTEGER)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
		`INSERT INTO todo_shed (todo_id, shed_id, amount) VALUES (10, 1, 5)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return NewSQLRepository(db, DialectMySQL)
}

func pivotRelation() RelationManager {
	return RelationManager{
		Kind: "belongsToMany", RelatedTable: "sheds", LabelField: "name", ValueField: "id",
		PivotTable: "todo_shed", PivotForeignKey: "todo_id", PivotRelatedKey: "shed_id",
		PivotFields: []FieldSchema{{Type: "number"}},
	}
}

func TestRelationRepositoryPivot(t *testing.T) {
	repo := relationTestDB(t)
	owner := &Resource{Resource: "todos", Table: "todos"}
	m := pivotRelation()
	m.PivotFields[0].Name = "amount"
	rc := RelationContext{Manager: &m, Owner: owner, OwnerID: "10"}
	ctx := context.Background()

	attached, err := repo.Related(ctx, rc)
	if err != nil || len(attached) != 1 || toString(attached[0]["name"]) != "North" {
		t.Fatalf("attached=%v err=%v", attached, err)
	}

	available, err := repo.Available(ctx, rc)
	if err != nil || len(available) != 1 || toString(available[0].Value) != "2" {
		t.Fatalf("available=%v err=%v", available, err)
	}

	if err := repo.Attach(ctx, rc, "2", map[string]any{"amount": 7}); err != nil {
		t.Fatal(err)
	}
	available, _ = repo.Available(ctx, rc)
	if len(available) != 0 {
		t.Fatalf("available after attach: %v", available)
	}

	if err := repo.Detach(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	attached, _ = repo.Related(ctx, rc)
	if len(attached) != 1 || toString(attached[0]["id"]) != "2" {
		t.Fatalf("attached after detach: %v", attached)
	}

	// injection attempt: identifiers come from YAML and are validated
	bad := rc
	bad.Manager = &RelationManager{Kind: "belongsToMany", RelatedTable: `sheds; DROP TABLE sheds`,
		PivotTable: "todo_shed", PivotForeignKey: "todo_id", PivotRelatedKey: "shed_id"}
	if _, err := repo.Related(ctx, bad); err == nil {
		t.Fatal("want invalid identifier error")
	}
}
