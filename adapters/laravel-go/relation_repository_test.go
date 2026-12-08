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

func TestRelationRepositoryMorphToManyAvailable(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT)`,
		`CREATE TABLE todo_comment (todo_id INTEGER, comment_id INTEGER, commentable_type TEXT)`,
		`INSERT INTO comments (id, body) VALUES (1, 'c1'), (2, 'c2'), (3, 'c3')`,
		// 1 attached under the owner morph type (excluded), 2 only under another
		// morph type (still available), 3 unattached (available).
		`INSERT INTO todo_comment (todo_id, comment_id, commentable_type) VALUES (5, 1, 'App\Todo'), (5, 2, 'App\Other')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "morphToMany", RelatedTable: "comments", LabelField: "body", ValueField: "id",
		PivotTable: "todo_comment", PivotForeignKey: "todo_id", PivotRelatedKey: "comment_id",
		MorphName: "commentable"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos", ModelClass: "App\\Todo"}, OwnerID: "5"}
	available, err := repo.Available(context.Background(), rc)
	if err != nil {
		t.Fatalf("morphToMany Available: %v", err)
	}
	if len(available) != 2 || toString(available[0].Value) != "2" || toString(available[1].Value) != "3" {
		t.Fatalf("available=%v want ids 2,3", available)
	}
}

func TestRelationRepositoryUpdateRelatedPivotRequiresAttachment(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_shed (todo_id INTEGER, shed_id INTEGER)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South'), (3, 'East')`,
		`INSERT INTO todo_shed (todo_id, shed_id) VALUES (10, 1), (99, 3)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := pivotRelation()
	m.PivotFields = nil
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	ctx := context.Background()
	relatedShed := &Resource{Resource: "sheds", Table: "sheds", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name": {Type: "text"},
	}}}
	rc.Related = relatedShed
	for _, id := range []string{"2", "3"} {
		if err := repo.UpdateRelated(ctx, rc, id, map[string]any{"name": "stolen"}); err == nil {
			t.Fatalf("update unattached shed %s: want error", id)
		}
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM sheds WHERE id = 2`).Scan(&name); err != nil || name != "South" {
		t.Fatalf("unattached shed mutated: name=%q err=%v", name, err)
	}
	if err := db.QueryRow(`SELECT name FROM sheds WHERE id = 3`).Scan(&name); err != nil || name != "East" {
		t.Fatalf("other owner's shed mutated: name=%q err=%v", name, err)
	}
	if err := repo.UpdateRelated(ctx, rc, "1", map[string]any{"name": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT name FROM sheds WHERE id = 1`).Scan(&name); err != nil || name != "Renamed" {
		t.Fatalf("attached shed not updated: name=%q err=%v", name, err)
	}
}

func TestRelationRepositoryUpdateRelatedMorphToManyRequiresAttachment(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT)`,
		`CREATE TABLE todo_comment (todo_id INTEGER, comment_id INTEGER, commentable_type TEXT)`,
		`INSERT INTO comments (id, body) VALUES (1, 'c1'), (2, 'c2'), (3, 'c3')`,
		`INSERT INTO todo_comment (todo_id, comment_id, commentable_type) VALUES (5, 1, 'App\Todo'), (5, 2, 'App\Other')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "morphToMany", RelatedTable: "comments", LabelField: "body", ValueField: "id",
		PivotTable: "todo_comment", PivotForeignKey: "todo_id", PivotRelatedKey: "comment_id",
		MorphName: "commentable"}
	relatedRes := &Resource{Resource: "comments", Table: "comments", Form: &FormSchema{Fields: map[string]FieldSchema{
		"body": {Type: "text"},
	}}}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos", ModelClass: "App\\Todo"}, OwnerID: "5", Related: relatedRes}
	ctx := context.Background()
	// 2 is attached only under another morph type; 3 is not attached at all.
	for _, id := range []string{"2", "3"} {
		if err := repo.UpdateRelated(ctx, rc, id, map[string]any{"body": "stolen"}); err == nil {
			t.Fatalf("update comment %s: want error", id)
		}
	}
	var body string
	if err := db.QueryRow(`SELECT body FROM comments WHERE id = 2`).Scan(&body); err != nil || body != "c2" {
		t.Fatalf("other-morph comment mutated: body=%q err=%v", body, err)
	}
	if err := repo.UpdateRelated(ctx, rc, "1", map[string]any{"body": "renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT body FROM comments WHERE id = 1`).Scan(&body); err != nil || body != "renamed" {
		t.Fatalf("attached comment not updated: body=%q err=%v", body, err)
	}
}

func TestRelationRepositoryUpdateRelatedBelongsToRequiresOwnerFK(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE owners (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, shed_id INTEGER)`,
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`INSERT INTO owners (id, name, shed_id) VALUES (1, 'Owner', 1)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	bt := RelationManager{Kind: "belongsTo", RelatedTable: "sheds", ForeignKey: "shed_id", LabelField: "name"}
	relatedRes := &Resource{Resource: "sheds", Table: "sheds", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name": {Type: "text"},
	}}}
	rc := RelationContext{Manager: &bt, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1", Related: relatedRes}
	ctx := context.Background()
	if err := repo.UpdateRelated(ctx, rc, "2", map[string]any{"name": "stolen"}); err == nil {
		t.Fatal("update shed not referenced by owner: want error")
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM sheds WHERE id = 2`).Scan(&name); err != nil || name != "South" {
		t.Fatalf("unreferenced shed mutated: name=%q err=%v", name, err)
	}
	if err := repo.UpdateRelated(ctx, rc, "1", map[string]any{"name": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT name FROM sheds WHERE id = 1`).Scan(&name); err != nil || name != "Renamed" {
		t.Fatalf("referenced shed not updated: name=%q err=%v", name, err)
	}
}

func TestRelationRepositoryDeleteRelatedHasManyAndMorphManyRequiresOwnership(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, owner_id INTEGER)`,
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, commentable_type TEXT, commentable_id INTEGER)`,
		`INSERT INTO sheds (id, name, owner_id) VALUES (1, 'mine', 1), (2, 'foreign', 2)`,
		`INSERT INTO comments (id, body, commentable_type, commentable_id) VALUES (1, 'mine', 'App\Todo', 5), (2, 'foreign', 'App\Other', 5), (3, 'foreign', 'App\Todo', 9)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	count := func(query string, arg any) int {
		var n int
		if err := db.QueryRow(query, arg).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	hm := RelationManager{Kind: "hasMany", RelatedTable: "sheds", ForeignKey: "owner_id", LabelField: "name"}
	rc := RelationContext{Manager: &hm, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1"}
	if err := repo.DeleteRelated(ctx, rc, "2"); err == nil {
		t.Fatal("delete foreign hasMany child: want error")
	}
	if count(`SELECT COUNT(*) FROM sheds WHERE id = ?`, "2") != 1 {
		t.Fatal("foreign hasMany child was deleted")
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT COUNT(*) FROM sheds WHERE id = ?`, "1") != 0 {
		t.Fatal("owned hasMany child was not deleted")
	}

	mm := RelationManager{Kind: "morphMany", RelatedTable: "comments", ForeignKey: "commentable_id", MorphName: "commentable", LabelField: "body"}
	rc = RelationContext{Manager: &mm, Owner: &Resource{Resource: "todos", Table: "todos", ModelClass: "App\\Todo"}, OwnerID: "5"}
	// 2: same owner id, wrong morph type. 3: right morph type, wrong owner id.
	for _, id := range []string{"2", "3"} {
		if err := repo.DeleteRelated(ctx, rc, id); err == nil {
			t.Fatalf("delete foreign morphMany child %s: want error", id)
		}
		if count(`SELECT COUNT(*) FROM comments WHERE id = ?`, id) != 1 {
			t.Fatalf("foreign morphMany child %s was deleted", id)
		}
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT COUNT(*) FROM comments WHERE id = ?`, "1") != 0 {
		t.Fatal("owned morphMany child was not deleted")
	}
}

func TestRelationRepositoryDeleteRelatedPivotRequiresAttachment(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_shed (todo_id INTEGER, shed_id INTEGER)`,
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT)`,
		`CREATE TABLE todo_comment (todo_id INTEGER, comment_id INTEGER, commentable_type TEXT)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South'), (3, 'East')`,
		`INSERT INTO todo_shed (todo_id, shed_id) VALUES (10, 1), (99, 2)`,
		`INSERT INTO comments (id, body) VALUES (1, 'c1'), (2, 'c2'), (3, 'c3')`,
		`INSERT INTO todo_comment (todo_id, comment_id, commentable_type) VALUES (5, 1, 'App\Todo'), (5, 1, 'App\Other'), (5, 2, 'App\Other')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	count := func(query string, args ...any) int {
		var n int
		if err := db.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	m := pivotRelation()
	m.PivotFields = nil
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	// 2 attached to another owner only; 3 unattached.
	for _, id := range []string{"2", "3"} {
		if err := repo.DeleteRelated(ctx, rc, id); err == nil {
			t.Fatalf("delete unattached shed %s: want error", id)
		}
		if count(`SELECT COUNT(*) FROM sheds WHERE id = ?`, id) != 1 {
			t.Fatalf("unattached shed %s was deleted", id)
		}
	}
	if count(`SELECT COUNT(*) FROM todo_shed WHERE todo_id = 99 AND shed_id = 2`) != 1 {
		t.Fatal("other owner's pivot row was removed")
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT COUNT(*) FROM sheds WHERE id = 1`) != 0 || count(`SELECT COUNT(*) FROM todo_shed WHERE todo_id = 10 AND shed_id = 1`) != 0 {
		t.Fatal("attached shed/pivot was not deleted")
	}

	// morphToMany: membership must match the owner morph type. Comment 1 is
	// attached under App\Todo (and separately under App\Other); comment 2 only
	// under App\Other; comment 3 is unattached.
	mm := RelationManager{Kind: "morphToMany", RelatedTable: "comments", LabelField: "body", ValueField: "id",
		PivotTable: "todo_comment", PivotForeignKey: "todo_id", PivotRelatedKey: "comment_id",
		MorphName: "commentable"}
	rc = RelationContext{Manager: &mm, Owner: &Resource{Resource: "todos", Table: "todos", ModelClass: "App\\Todo"}, OwnerID: "5"}
	for _, id := range []string{"2", "3"} {
		if err := repo.DeleteRelated(ctx, rc, id); err == nil {
			t.Fatalf("delete comment %s: want error", id)
		}
		if count(`SELECT COUNT(*) FROM comments WHERE id = ?`, id) != 1 {
			t.Fatalf("comment %s was deleted", id)
		}
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT COUNT(*) FROM comments WHERE id = 1`) != 0 {
		t.Fatal("attached comment was not deleted")
	}
	if count(`SELECT COUNT(*) FROM todo_comment WHERE todo_id = 5 AND comment_id = 1 AND commentable_type = 'App\Todo'`) != 0 {
		t.Fatal("owner-morph pivot row remains")
	}
	if count(`SELECT COUNT(*) FROM todo_comment WHERE todo_id = 5 AND comment_id = 1 AND commentable_type = 'App\Other'`) != 1 {
		t.Fatal("other-morph pivot row was removed")
	}
}

func TestRelationRepositoryDeleteRelatedBelongsToRequiresOwnerFK(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE owners (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, shed_id INTEGER)`,
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`INSERT INTO owners (id, name, shed_id) VALUES (1, 'Owner', 1)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	bt := RelationManager{Kind: "belongsTo", RelatedTable: "sheds", ForeignKey: "shed_id", LabelField: "name"}
	rc := RelationContext{Manager: &bt, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1"}
	ctx := context.Background()

	if err := repo.DeleteRelated(ctx, rc, "2"); err == nil {
		t.Fatal("delete shed not referenced by owner: want error")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sheds WHERE id = 2`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("unreferenced shed deleted: count=%d err=%v", n, err)
	}
	var fk any
	if err := db.QueryRow(`SELECT shed_id FROM owners WHERE id = 1`).Scan(&fk); err != nil || toString(fk) != "1" {
		t.Fatalf("owner FK cleared by deleting another shed: fk=%v err=%v", fk, err)
	}

	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM sheds WHERE id = 1`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("referenced shed not deleted: count=%d err=%v", n, err)
	}
	if err := db.QueryRow(`SELECT shed_id FROM owners WHERE id = 1`).Scan(&fk); err != nil || fk != nil {
		t.Fatalf("owner FK not cleared after delete: fk=%v err=%v", fk, err)
	}
}

func TestRelationRepositoryPivotCustomValueUpdateDelete(t *testing.T) {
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
		PivotTable: "todo_project", PivotForeignKey: "todo_id", PivotRelatedKey: "project_code"}
	relatedRes := &Resource{Resource: "projects", Table: "projects", Form: &FormSchema{Fields: map[string]FieldSchema{
		"label": {Type: "text"},
		"code":  {Type: "text"},
	}}}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10", Related: relatedRes}
	ctx := context.Background()

	// Unattached P2 rejected under both its code and its numeric id.
	for _, id := range []string{"P2", "2"} {
		if err := repo.UpdateRelated(ctx, rc, id, map[string]any{"label": "stolen"}); err == nil {
			t.Fatalf("update unattached project %q: want error", id)
		}
	}
	var label string
	if err := db.QueryRow(`SELECT label FROM projects WHERE code = 'P2'`).Scan(&label); err != nil || label != "Beta" {
		t.Fatalf("unattached project mutated: label=%q err=%v", label, err)
	}
	// Attached P1 accepted under both its code (pivot value) and its id.
	for _, id := range []string{"P1", "1"} {
		if err := repo.UpdateRelated(ctx, rc, id, map[string]any{"label": "Renamed"}); err != nil {
			t.Fatalf("update attached project %q: %v", id, err)
		}
	}
	if err := db.QueryRow(`SELECT label FROM projects WHERE code = 'P1'`).Scan(&label); err != nil || label != "Renamed" {
		t.Fatalf("attached project not updated: label=%q err=%v", label, err)
	}
	if err := repo.DeleteRelated(ctx, rc, "P2"); err == nil {
		t.Fatal("delete unattached project: want error")
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM projects WHERE code = 'P1'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("attached project not deleted: count=%d err=%v", n, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM todo_project WHERE todo_id = 10 AND project_code = 'P1'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("pivot row not detached on delete: count=%d err=%v", n, err)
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
