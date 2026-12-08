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

func TestRelationRepositorySyncPivotAndCustomValue(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE projects (id INTEGER PRIMARY KEY AUTOINCREMENT, code TEXT, label TEXT)`,
		`CREATE TABLE todo_project (todo_id INTEGER, project_code TEXT, amount INTEGER)`,
		`INSERT INTO projects (id, code, label) VALUES (1, 'P1', 'Alpha'), (2, 'P2', 'Beta')`,
		`INSERT INTO todo_project (todo_id, project_code, amount) VALUES (10, 'P1', 5)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "projects", LabelField: "label", ValueField: "code",
		PivotTable: "todo_project", PivotForeignKey: "todo_id", PivotRelatedKey: "project_code",
		PivotFields: []FieldSchema{{Type: "number"}}}
	m.PivotFields[0].Name = "amount"
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	ctx := context.Background()

	attached, err := repo.Related(ctx, rc)
	if err != nil || len(attached) != 1 || toString(attached[0]["code"]) != "P1" {
		t.Fatalf("attached=%v err=%v", attached, err)
	}
	available, err := repo.Available(ctx, rc)
	if err != nil || len(available) != 1 || toString(available[0].Value) != "P2" {
		t.Fatalf("available=%v err=%v", available, err)
	}

	// Sync wants P2 (duplicate input must not double-insert): detach P1, attach P2.
	if err := repo.Sync(ctx, rc, []string{"P2", "P2"}, map[string]map[string]any{"P2": {"amount": 11}}); err != nil {
		t.Fatal(err)
	}
	attached, _ = repo.Related(ctx, rc)
	if len(attached) != 1 || toString(attached[0]["code"]) != "P2" {
		t.Fatalf("after sync attach: %v", attached)
	}
	var amount int
	if err := db.QueryRow(`SELECT amount FROM todo_project WHERE todo_id = ? AND project_code = ?`, "10", "P2").Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 11 {
		t.Fatalf("pivot amount after sync: %d", amount)
	}

	// Sync on an already-attached custom value must update the pivot, not duplicate.
	if err := repo.Sync(ctx, rc, []string{"P2"}, map[string]map[string]any{"P2": {"amount": 9}}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT amount FROM todo_project WHERE todo_id = ? AND project_code = ?`, "10", "P2").Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 9 {
		t.Fatalf("pivot amount after sync update: %d", amount)
	}

	// Sync with an empty want detaches everything.
	if err := repo.Sync(ctx, rc, []string{}, map[string]map[string]any{}); err != nil {
		t.Fatal(err)
	}
	attached, _ = repo.Related(ctx, rc)
	if len(attached) != 0 {
		t.Fatalf("after sync detach: %v", attached)
	}
}

func TestRelationRepositoryMorphToManyInvalidMorphName(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, commentable_type TEXT, commentable_id INTEGER)`,
		`CREATE TABLE todo_comment (todo_id INTEGER, comment_id INTEGER, amount INTEGER)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "morphToMany", RelatedTable: "comments", LabelField: "body", ValueField: "id",
		PivotTable: "todo_comment", PivotForeignKey: "todo_id", PivotRelatedKey: "comment_id",
		MorphName: "comment;able"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos", ModelClass: "App\\Todo"}, OwnerID: "5"}
	ctx := context.Background()
	if _, err := repo.Related(ctx, rc); err == nil {
		t.Fatal("want invalid morphName error from related")
	}
	if _, err := repo.Available(ctx, rc); err == nil {
		t.Fatal("want invalid morphName error from available")
	}
}
