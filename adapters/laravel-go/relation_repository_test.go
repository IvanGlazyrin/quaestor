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

func TestRelationRepositorySyncNilPivotKeepsValues(t *testing.T) {
	repo := relationTestDB(t)
	m := pivotRelation()
	m.PivotFields[0].Name = "amount"
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	ctx := context.Background()
	// Existing pivot row: todo 10 -> shed 1, amount 5. A nil pivot must not wipe it.
	if err := repo.Sync(ctx, rc, []string{"1"}, nil); err != nil {
		t.Fatal(err)
	}
	var amount int
	if err := repo.DB.QueryRow(`SELECT amount FROM todo_shed WHERE todo_id = ? AND shed_id = ?`, "10", "1").Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 5 {
		t.Fatalf("nil pivot must not overwrite existing value, got %d", amount)
	}
}

func TestRelationRepositoryMorphToManyUpdateDetach(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, commentable_type TEXT, commentable_id INTEGER)`,
		`CREATE TABLE todo_comment (todo_id INTEGER, comment_id INTEGER, amount INTEGER, commentable_type TEXT)`,
		`INSERT INTO comments (id, body, commentable_type, commentable_id) VALUES (1, 'c1', 'App\Todo', 5), (2, 'c2', 'App\Todo', 5), (3, 'c3', 'App\Other', 9)`,
		`INSERT INTO todo_comment (todo_id, comment_id, amount, commentable_type) VALUES (5, 1, 7, 'App\Todo'), (5, 1, 99, 'App\Other')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "morphToMany", RelatedTable: "comments", LabelField: "body", ValueField: "id",
		PivotTable: "todo_comment", PivotForeignKey: "todo_id", PivotRelatedKey: "comment_id",
		MorphName: "commentable", PivotFields: []FieldSchema{{Type: "number"}}}
	m.PivotFields[0].Name = "amount"
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos", ModelClass: "App\\Todo"}, OwnerID: "5"}
	ctx := context.Background()

	if err := repo.Sync(ctx, rc, []string{"1"}, map[string]map[string]any{"1": {"amount": 11}}); err != nil {
		t.Fatal(err)
	}
	var amount int
	if err := db.QueryRow(`SELECT amount FROM todo_comment WHERE todo_id = ? AND comment_id = ? AND commentable_type = ?`,
		"5", "1", "App\\Todo").Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 11 {
		t.Fatalf("morph update amount: %d", amount)
	}
	if err := db.QueryRow(`SELECT amount FROM todo_comment WHERE todo_id = ? AND comment_id = ? AND commentable_type = ?`,
		"5", "1", "App\\Other").Scan(&amount); err != nil {
		t.Fatal(err)
	}
	if amount != 99 {
		t.Fatalf("morph update touched other morph type, amount=%d", amount)
	}

	// Detach must be scoped to the owner morph type too.
	if err := repo.Detach(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todo_comment WHERE todo_id = ? AND comment_id = ? AND commentable_type = ?`,
		"5", "1", "App\\Todo").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("morph detach did not remove row, count=%d", count)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM todo_comment WHERE todo_id = ? AND comment_id = ? AND commentable_type = ?`,
		"5", "1", "App\\Other").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("morph detach touched other morph type, count=%d", count)
	}
}

func TestRelationRepositoryHasManyAndBelongsTo(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE owners (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, shed_id INTEGER)`,
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, owner_id INTEGER)`,
		`INSERT INTO owners (id, name, shed_id) VALUES (1, 'Owner', 2)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	ownerRes := &Resource{Resource: "owners", Table: "owners"}
	relatedRes := &Resource{Resource: "sheds", Table: "sheds", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name":    {Type: "text"},
		"owner_id": {Type: "number"},
	}}}

	// hasMany: sheds.owner_id -> owners.id
	hm := RelationManager{Kind: "hasMany", RelatedTable: "sheds", ForeignKey: "owner_id", LabelField: "name"}
	rc := RelationContext{Manager: &hm, Owner: ownerRes, OwnerID: "1", Related: relatedRes}

	if _, err := repo.CreateRelated(ctx, rc, map[string]any{"name": "New shed"}); err != nil {
		t.Fatal(err)
	}
	related, err := repo.Related(ctx, rc)
	if err != nil || len(related) != 1 || toString(related[0]["name"]) != "New shed" {
		t.Fatalf("hasMany related=%v err=%v", related, err)
	}
	id := toString(related[0]["id"])
	if err := repo.UpdateRelated(ctx, rc, id, map[string]any{"name": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	var updatedName string
	if err := repo.DB.QueryRow(`SELECT name FROM sheds WHERE id = ?`, id).Scan(&updatedName); err != nil {
		t.Fatal(err)
	}
	if updatedName != "Renamed" {
		t.Fatalf("update related did not persist, got %q", updatedName)
	}
	if err := repo.DeleteRelated(ctx, rc, id); err != nil {
		t.Fatal(err)
	}
	related, _ = repo.Related(ctx, rc)
	if len(related) != 0 {
		t.Fatalf("after delete: %v", related)
	}

	// belongsTo: owners.shed_id -> sheds.id
	bt := RelationManager{Kind: "belongsTo", RelatedTable: "sheds", ForeignKey: "shed_id", LabelField: "name"}
	rc = RelationContext{Manager: &bt, Owner: ownerRes, OwnerID: "1", Related: relatedRes}
	rel, err := repo.Related(ctx, rc)
	if err != nil || len(rel) != 1 || toString(rel[0]["name"]) != "South" {
		t.Fatalf("belongsTo related=%v err=%v", rel, err)
	}
	// belongsTo create: insert the related row, then point the owner FK at it.
	if _, err := repo.CreateRelated(ctx, rc, map[string]any{"name": "Solo shed"}); err != nil {
		t.Fatal(err)
	}
	var shedID int64
	if err := repo.DB.QueryRow(`SELECT shed_id FROM owners WHERE id = ?`, "1").Scan(&shedID); err != nil {
		t.Fatal(err)
	}
	if shedID != 4 {
		t.Fatalf("belongsTo create should set owner fk to the new related id, got %d", shedID)
	}
	if err := repo.DeleteRelated(ctx, rc, "4"); err != nil {
		t.Fatal(err)
	}

	if err := repo.Attach(ctx, rc, "1", nil); err != nil {
		t.Fatal(err)
	}
	rel, _ = repo.Related(ctx, rc)
	if len(rel) != 1 || toString(rel[0]["name"]) != "North" {
		t.Fatalf("belongsTo after attach: %v", rel)
	}

	// belongsTo detach clears the owner FK; related delete detaches first, then removes the row.
	if err := repo.Detach(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if rel, _ = repo.Related(ctx, rc); len(rel) != 0 {
		t.Fatalf("belongsTo after detach: %v", rel)
	}
	if err := repo.Attach(ctx, rc, "2", nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteRelated(ctx, rc, "2"); err != nil {
		t.Fatal(err)
	}
	var shedRowCount int
	if err := repo.DB.QueryRow(`SELECT COUNT(*) FROM sheds WHERE id = ?`, "2").Scan(&shedRowCount); err != nil {
		t.Fatal(err)
	}
	if shedRowCount != 0 {
		t.Fatalf("belongsTo delete should remove related row, got %d", shedRowCount)
	}
	if rel, _ = repo.Related(ctx, rc); len(rel) != 0 {
		t.Fatalf("belongsTo after delete: %v", rel)
	}
}

func TestRelationRepositoryMorphMany(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, commentable_type TEXT, commentable_id INTEGER)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	rc := RelationContext{
		Manager: &RelationManager{Kind: "morphMany", RelatedTable: "comments", ForeignKey: "commentable_id", MorphName: "commentable", LabelField: "body"},
		Owner:   &Resource{Resource: "todos", Table: "todos", ModelClass: "App\\Todo"},
		OwnerID: "5",
	}
	if _, err := repo.CreateRelated(context.Background(), rc, map[string]any{"body": "hi"}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Related(context.Background(), rc)
	if err != nil || len(got) != 1 {
		t.Fatalf("morph related=%v err=%v", got, err)
	}
}
