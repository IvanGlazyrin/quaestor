package laravelgo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func relationTestDB(t *testing.T) *SQLRepository {
	t.Helper()
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, is_active INTEGER DEFAULT 1)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, amount INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South')`,
		`INSERT INTO todo_tag (todo_id, tag_id, amount) VALUES (10, 1, 5)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return NewSQLRepository(db, DialectMySQL)
}

func pivotRelation() RelationManager {
	return RelationManager{
		Kind: "belongsToMany", RelatedTable: "tags", LabelField: "name", ValueField: "id",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id",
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
	bad.Manager = &RelationManager{Kind: "belongsToMany", RelatedTable: `tags; DROP TABLE tags`,
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id"}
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
	// Existing pivot row: todo 10 -> tag 1, amount 5. A nil pivot must not wipe it.
	if err := repo.Sync(ctx, rc, []string{"1"}, nil); err != nil {
		t.Fatal(err)
	}
	var amount int
	if err := repo.DB.QueryRow(`SELECT amount FROM todo_tag WHERE todo_id = ? AND tag_id = ?`, "10", "1").Scan(&amount); err != nil {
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
		`CREATE TABLE owners (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, tag_id INTEGER)`,
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, owner_id INTEGER)`,
		`INSERT INTO owners (id, name, tag_id) VALUES (1, 'Owner', 2)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	ownerRes := &Resource{Resource: "owners", Table: "owners"}
	relatedRes := &Resource{Resource: "tags", Table: "tags", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name":     {Type: "text"},
		"owner_id": {Type: "number"},
	}}}

	// hasMany: tags.owner_id -> owners.id
	hm := RelationManager{Kind: "hasMany", RelatedTable: "tags", ForeignKey: "owner_id", LabelField: "name"}
	rc := RelationContext{Manager: &hm, Owner: ownerRes, OwnerID: "1", Related: relatedRes}

	if _, err := repo.CreateRelated(ctx, rc, map[string]any{"name": "New tag"}); err != nil {
		t.Fatal(err)
	}
	related, err := repo.Related(ctx, rc)
	if err != nil || len(related) != 1 || toString(related[0]["name"]) != "New tag" {
		t.Fatalf("hasMany related=%v err=%v", related, err)
	}
	id := toString(related[0]["id"])
	if err := repo.UpdateRelated(ctx, rc, id, map[string]any{"name": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	var updatedName string
	if err := repo.DB.QueryRow(`SELECT name FROM tags WHERE id = ?`, id).Scan(&updatedName); err != nil {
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

	// belongsTo: owners.tag_id -> tags.id
	bt := RelationManager{Kind: "belongsTo", RelatedTable: "tags", ForeignKey: "tag_id", LabelField: "name"}
	rc = RelationContext{Manager: &bt, Owner: ownerRes, OwnerID: "1", Related: relatedRes}
	rel, err := repo.Related(ctx, rc)
	if err != nil || len(rel) != 1 || toString(rel[0]["name"]) != "South" {
		t.Fatalf("belongsTo related=%v err=%v", rel, err)
	}
	// belongsTo create: insert the related row, then point the owner FK at it.
	if _, err := repo.CreateRelated(ctx, rc, map[string]any{"name": "Solo tag"}); err != nil {
		t.Fatal(err)
	}
	var tagID int64
	if err := repo.DB.QueryRow(`SELECT tag_id FROM owners WHERE id = ?`, "1").Scan(&tagID); err != nil {
		t.Fatal(err)
	}
	if tagID != 4 {
		t.Fatalf("belongsTo create should set owner fk to the new related id, got %d", tagID)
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
	var tagRowCount int
	if err := repo.DB.QueryRow(`SELECT COUNT(*) FROM tags WHERE id = ?`, "2").Scan(&tagRowCount); err != nil {
		t.Fatal(err)
	}
	if tagRowCount != 0 {
		t.Fatalf("belongsTo delete should remove related row, got %d", tagRowCount)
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
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South'), (3, 'East')`,
		`INSERT INTO todo_tag (todo_id, tag_id) VALUES (10, 1), (99, 3)`,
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
	relatedTag := &Resource{Resource: "tags", Table: "tags", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name": {Type: "text"},
	}}}
	rc.Related = relatedTag
	for _, id := range []string{"2", "3"} {
		if err := repo.UpdateRelated(ctx, rc, id, map[string]any{"name": "stolen"}); err == nil {
			t.Fatalf("update unattached tag %s: want error", id)
		}
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM tags WHERE id = 2`).Scan(&name); err != nil || name != "South" {
		t.Fatalf("unattached tag mutated: name=%q err=%v", name, err)
	}
	if err := db.QueryRow(`SELECT name FROM tags WHERE id = 3`).Scan(&name); err != nil || name != "East" {
		t.Fatalf("other owner's tag mutated: name=%q err=%v", name, err)
	}
	if err := repo.UpdateRelated(ctx, rc, "1", map[string]any{"name": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT name FROM tags WHERE id = 1`).Scan(&name); err != nil || name != "Renamed" {
		t.Fatalf("attached tag not updated: name=%q err=%v", name, err)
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
		`CREATE TABLE owners (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, tag_id INTEGER)`,
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`INSERT INTO owners (id, name, tag_id) VALUES (1, 'Owner', 1)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	bt := RelationManager{Kind: "belongsTo", RelatedTable: "tags", ForeignKey: "tag_id", LabelField: "name"}
	relatedRes := &Resource{Resource: "tags", Table: "tags", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name": {Type: "text"},
	}}}
	rc := RelationContext{Manager: &bt, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1", Related: relatedRes}
	ctx := context.Background()
	if err := repo.UpdateRelated(ctx, rc, "2", map[string]any{"name": "stolen"}); err == nil {
		t.Fatal("update tag not referenced by owner: want error")
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM tags WHERE id = 2`).Scan(&name); err != nil || name != "South" {
		t.Fatalf("unreferenced tag mutated: name=%q err=%v", name, err)
	}
	if err := repo.UpdateRelated(ctx, rc, "1", map[string]any{"name": "Renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT name FROM tags WHERE id = 1`).Scan(&name); err != nil || name != "Renamed" {
		t.Fatalf("referenced tag not updated: name=%q err=%v", name, err)
	}
}

func TestRelationRepositoryDeleteRelatedHasManyAndMorphManyRequiresOwnership(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, owner_id INTEGER)`,
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, commentable_type TEXT, commentable_id INTEGER)`,
		`INSERT INTO tags (id, name, owner_id) VALUES (1, 'mine', 1), (2, 'foreign', 2)`,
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

	hm := RelationManager{Kind: "hasMany", RelatedTable: "tags", ForeignKey: "owner_id", LabelField: "name"}
	rc := RelationContext{Manager: &hm, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1"}
	if err := repo.DeleteRelated(ctx, rc, "2"); err == nil {
		t.Fatal("delete foreign hasMany child: want error")
	}
	if count(`SELECT COUNT(*) FROM tags WHERE id = ?`, "2") != 1 {
		t.Fatal("foreign hasMany child was deleted")
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT COUNT(*) FROM tags WHERE id = ?`, "1") != 0 {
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
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER)`,
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT)`,
		`CREATE TABLE todo_comment (todo_id INTEGER, comment_id INTEGER, commentable_type TEXT)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South'), (3, 'East')`,
		`INSERT INTO todo_tag (todo_id, tag_id) VALUES (10, 1), (99, 2)`,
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
			t.Fatalf("delete unattached tag %s: want error", id)
		}
		if count(`SELECT COUNT(*) FROM tags WHERE id = ?`, id) != 1 {
			t.Fatalf("unattached tag %s was deleted", id)
		}
	}
	if count(`SELECT COUNT(*) FROM todo_tag WHERE todo_id = 99 AND tag_id = 2`) != 1 {
		t.Fatal("other owner's pivot row was removed")
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if count(`SELECT COUNT(*) FROM tags WHERE id = 1`) != 0 || count(`SELECT COUNT(*) FROM todo_tag WHERE todo_id = 10 AND tag_id = 1`) != 0 {
		t.Fatal("attached tag/pivot was not deleted")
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
		`CREATE TABLE owners (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, tag_id INTEGER)`,
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`INSERT INTO owners (id, name, tag_id) VALUES (1, 'Owner', 1)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North'), (2, 'South')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	bt := RelationManager{Kind: "belongsTo", RelatedTable: "tags", ForeignKey: "tag_id", LabelField: "name"}
	rc := RelationContext{Manager: &bt, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1"}
	ctx := context.Background()

	if err := repo.DeleteRelated(ctx, rc, "2"); err == nil {
		t.Fatal("delete tag not referenced by owner: want error")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tags WHERE id = 2`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("unreferenced tag deleted: count=%d err=%v", n, err)
	}
	var fk any
	if err := db.QueryRow(`SELECT tag_id FROM owners WHERE id = 1`).Scan(&fk); err != nil || toString(fk) != "1" {
		t.Fatalf("owner FK cleared by deleting another tag: fk=%v err=%v", fk, err)
	}

	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM tags WHERE id = 1`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("referenced tag not deleted: count=%d err=%v", n, err)
	}
	if err := db.QueryRow(`SELECT tag_id FROM owners WHERE id = 1`).Scan(&fk); err != nil || fk != nil {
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

// relationPageDB seeds `tags` with n rows and attaches the first `attached`
// of them to owner 10 through todo_tag.
func relationPageDB(t *testing.T, tags, attached int) (*SQLRepository, RelationContext) {
	t.Helper()
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, UNIQUE(todo_id, tag_id))`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= tags; i++ {
		if _, err := db.Exec(`INSERT INTO tags (id, name) VALUES (?, ?)`, i, fmt.Sprintf("tag-%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= attached; i++ {
		if _, err := db.Exec(`INSERT INTO todo_tag (todo_id, tag_id) VALUES (10, ?)`, i); err != nil {
			t.Fatal(err)
		}
	}
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "tags", LabelField: "name", ValueField: "id",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	return NewSQLRepository(db, DialectMySQL), rc
}

func TestRelationRepositoryAvailableIsLimited(t *testing.T) {
	// A13: Available used to load every unattached row of the table; the
	// default must stay bounded so a large table cannot stall the form.
	repo, rc := relationPageDB(t, 300, 0)
	got, err := repo.Available(context.Background(), rc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != defaultRelationLimit {
		t.Fatalf("default Available = %d rows, want %d", len(got), defaultRelationLimit)
	}
}

func TestRelationRepositoryAvailablePagingAndCap(t *testing.T) {
	repo, rc := relationPageDB(t, 300, 1) // tag 1 attached -> available starts at 2
	ctx := context.Background()

	rc.Limit = 10
	got, err := repo.Available(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 10 || toString(got[0].Value) != "2" {
		t.Fatalf("perPage=10: got %d rows, first=%v", len(got), got[0].Value)
	}

	rc.Offset = 10
	got, _ = repo.Available(ctx, rc)
	if len(got) != 10 || toString(got[0].Value) != "12" {
		t.Fatalf("offset=10: got %d rows, first=%v", len(got), got[0].Value)
	}

	// A caller-provided perPage is capped.
	rc.Limit, rc.Offset = 10000, 0
	got, _ = repo.Available(ctx, rc)
	if len(got) != maxRelationLimit {
		t.Fatalf("perPage above the cap = %d rows, want %d", len(got), maxRelationLimit)
	}

	// Non-positive values fall back to the defaults.
	rc.Limit, rc.Offset = -5, -5
	got, _ = repo.Available(ctx, rc)
	if len(got) != defaultRelationLimit || toString(got[0].Value) != "2" {
		t.Fatalf("negative limit/offset: got %d rows, first=%v", len(got), got[0].Value)
	}

	// Internal reads can still see every row.
	rc.allRows = true
	got, _ = repo.Available(ctx, rc)
	if len(got) != 299 {
		t.Fatalf("allRows Available = %d rows, want 299", len(got))
	}
}

func TestRelationRepositoryAvailableSearch(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, 'Alpha'), (2, 'Beta'), (3, 'Gamma'), (4, 'delta')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "tags", LabelField: "name", ValueField: "id",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	ctx := context.Background()

	cases := []struct {
		search string
		want   []string
	}{
		{"et", []string{"2"}},   // label substring
		{"BETA", []string{"2"}}, // case-insensitive
		{"4", []string{"4"}},    // value (numeric key) match
		{"zzz", nil},            // no match
		{"' OR '1'='1", nil},    // parameterized: injection text is just a search term
	}
	for _, tc := range cases {
		rc.Search = tc.search
		got, err := repo.Available(ctx, rc)
		if err != nil {
			t.Fatalf("search %q: %v", tc.search, err)
		}
		var ids []string
		for _, o := range got {
			ids = append(ids, toString(o.Value))
		}
		if fmt.Sprint(ids) != fmt.Sprint(tc.want) {
			t.Fatalf("search %q -> %v, want %v", tc.search, ids, tc.want)
		}
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tags`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("tags table damaged after injection attempt: count=%d err=%v", n, err)
	}
}

func TestRelationRepositoryRelatedPaging(t *testing.T) {
	repo, rc := relationPageDB(t, 120, 120)
	ctx := context.Background()

	got, err := repo.Related(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != defaultRelationLimit {
		t.Fatalf("default Related = %d rows, want %d", len(got), defaultRelationLimit)
	}

	rc.Limit, rc.Offset = 10, 5
	got, _ = repo.Related(ctx, rc)
	if len(got) != 10 || toString(got[0]["id"]) != "6" || toString(got[9]["id"]) != "15" {
		t.Fatalf("page=2: got %d rows, ids %v..%v", len(got), got[0]["id"], got[len(got)-1]["id"])
	}

	rc.allRows = true
	got, _ = repo.Related(ctx, rc)
	if len(got) != 120 {
		t.Fatalf("allRows Related = %d rows, want 120", len(got))
	}
}

func TestRelationRepositoryHasManyRelatedPaging(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE children (id INTEGER PRIMARY KEY AUTOINCREMENT, owner_id INTEGER, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 60; i++ {
		if _, err := db.Exec(`INSERT INTO children (owner_id, name) VALUES (1, ?)`, fmt.Sprintf("child-%02d", i)); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "hasMany", RelatedTable: "children", ForeignKey: "owner_id", LabelField: "name"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1"}
	ctx := context.Background()

	got, err := repo.Related(ctx, rc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != defaultRelationLimit {
		t.Fatalf("default hasMany Related = %d rows, want %d", len(got), defaultRelationLimit)
	}
	rc.Limit = 1000 // capped at maxRelationLimit, still above 60
	got, _ = repo.Related(ctx, rc)
	if len(got) != 60 {
		t.Fatalf("hasMany Related with high limit = %d rows, want 60", len(got))
	}
}

func TestRelationRepositorySyncSeesAllRowsDespitePaging(t *testing.T) {
	// Sync diffs against the full attached set: a paged Related would re-attach
	// rows beyond the first page (duplicates or UNIQUE violations).
	repo, rc := relationPageDB(t, 60, 60)
	ids := make([]string, 0, 60)
	for i := 1; i <= 60; i++ {
		ids = append(ids, fmt.Sprintf("%d", i))
	}
	if err := repo.Sync(context.Background(), rc, ids, nil); err != nil {
		t.Fatalf("sync an unchanged 60-row relation: %v", err)
	}
	var n int
	if err := repo.DB.QueryRow(`SELECT COUNT(*) FROM todo_tag WHERE todo_id = 10`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 60 {
		t.Fatalf("pivot rows after sync = %d, want 60", n)
	}
}

func TestRelationRepositoryOwnershipSeesRowsBeyondPage(t *testing.T) {
	// Update/Delete authorize through Related; a paged read would reject rows
	// that exist beyond the first page.
	repo, rc := relationPageDB(t, 60, 60)
	rc.Related = &Resource{Resource: "tags", Table: "tags", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name": {Type: "text"},
	}}}
	if err := repo.UpdateRelated(context.Background(), rc, "60", map[string]any{"name": "renamed"}); err != nil {
		t.Fatalf("update row beyond the first page: %v", err)
	}
	var name string
	if err := repo.DB.QueryRow(`SELECT name FROM tags WHERE id = 60`).Scan(&name); err != nil || name != "renamed" {
		t.Fatalf("row 60 not updated: name=%q err=%v", name, err)
	}
}

func TestRelationRepositoryAvailablePagingStableWithDuplicateLabels(t *testing.T) {
	// N3: label is not unique, so a label-only ORDER BY leaves the tie order
	// (and thus the LIMIT/OFFSET page split) to the storage engine. Codes sort
	// differently from ids so a defined total order is observable.
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE projects (id INTEGER PRIMARY KEY AUTOINCREMENT, code TEXT, label TEXT)`,
		`CREATE TABLE todo_project (todo_id INTEGER, project_code TEXT)`,
		`INSERT INTO projects (id, code, label) VALUES (1, 'B', 'Same'), (2, 'C', 'Same'), (3, 'A', 'Same')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "projects", LabelField: "label", ValueField: "code",
		PivotTable: "todo_project", PivotForeignKey: "todo_id", PivotRelatedKey: "project_code"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	ctx := context.Background()
	page := func(offset int) []string {
		t.Helper()
		rc.Limit, rc.Offset = 2, offset
		got, err := repo.Available(ctx, rc)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(got))
		for _, o := range got {
			ids = append(ids, toString(o.Value))
		}
		return ids
	}
	page1, page2 := page(0), page(2)
	if fmt.Sprint(page1) != fmt.Sprint([]string{"A", "B"}) || fmt.Sprint(page2) != fmt.Sprint([]string{"C"}) {
		t.Fatalf("page order not stable: page1=%v page2=%v, want [A B] then [C]", page1, page2)
	}
	seen := map[string]bool{}
	for _, id := range append(append([]string{}, page1...), page2...) {
		if seen[id] {
			t.Fatalf("row %s appears on both pages", id)
		}
		seen[id] = true
	}
	if len(seen) != 3 {
		t.Fatalf("pages lost rows: saw %v", seen)
	}
}

func TestRelationRepositoryAvailableSearchTreatsWildcardsLiterally(t *testing.T) {
	// N4: % and _ from the search term must match literally, not as LIKE
	// wildcards.
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, '100%'), (2, '100abc'), (3, '100_'), (4, '100X'), (5, '100!%')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "tags", LabelField: "name", ValueField: "id",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	ctx := context.Background()
	cases := []struct {
		search string
		want   []string
	}{
		{"100%", []string{"1"}},  // % is literal, not "any suffix"
		{"100_", []string{"3"}},  // _ is literal, not "any single char"
		{"100!%", []string{"5"}}, // the escape character itself is escaped
		{`100\`, nil},            // no row contains a backslash
	}
	for _, tc := range cases {
		rc.Search = tc.search
		got, err := repo.Available(ctx, rc)
		if err != nil {
			t.Fatalf("search %q: %v", tc.search, err)
		}
		var ids []string
		for _, o := range got {
			ids = append(ids, toString(o.Value))
		}
		if fmt.Sprint(ids) != fmt.Sprint(tc.want) {
			t.Fatalf("search %q -> %v, want %v", tc.search, ids, tc.want)
		}
	}
}

func TestRelationRepositoryHasOne(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE owners (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE profiles (id INTEGER PRIMARY KEY AUTOINCREMENT, owner_id INTEGER, bio TEXT)`,
		`INSERT INTO owners (id, name) VALUES (1, 'Owner'), (2, 'Other'), (3, 'Fresh')`,
		`INSERT INTO profiles (id, owner_id, bio) VALUES (1, 1, 'mine'), (2, 2, 'foreign')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	m := RelationManager{Kind: "hasOne", RelatedTable: "profiles", ForeignKey: "owner_id", LabelField: "bio"}
	relatedRes := &Resource{Resource: "profiles", Table: "profiles", Form: &FormSchema{Fields: map[string]FieldSchema{
		"bio":      {Type: "text"},
		"owner_id": {Type: "number"},
	}}}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "owners", Table: "owners"}, OwnerID: "1", Related: relatedRes}

	// hasOne is hasMany limited to a single row.
	got, err := repo.Related(ctx, rc)
	if err != nil || len(got) != 1 || toString(got[0]["bio"]) != "mine" {
		t.Fatalf("hasOne related=%v err=%v", got, err)
	}

	// hasOne is singular: a second child for the same owner is refused instead
	// of silently violating the relation.
	if _, err := repo.CreateRelated(ctx, rc, map[string]any{"bio": "second"}); err == nil {
		t.Fatal("hasOne second create: want error")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM profiles WHERE owner_id = 1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("hasOne children after refused create: count=%d err=%v", n, err)
	}

	// Create through the relation binds the owner FK, never the submitted one.
	fresh := rc
	fresh.OwnerID = "3"
	if _, err := repo.CreateRelated(ctx, fresh, map[string]any{"bio": "new", "owner_id": "999"}); err != nil {
		t.Fatal(err)
	}
	var ownerID int
	if err := db.QueryRow(`SELECT owner_id FROM profiles WHERE bio = 'new'`).Scan(&ownerID); err != nil || ownerID != 3 {
		t.Fatalf("hasOne create owner_id=%d err=%v", ownerID, err)
	}

	// Ownership is checked like hasMany: another owner's child is untouchable.
	if err := repo.UpdateRelated(ctx, rc, "2", map[string]any{"bio": "stolen"}); err == nil {
		t.Fatal("update foreign hasOne child: want error")
	}
	if err := repo.DeleteRelated(ctx, rc, "2"); err == nil {
		t.Fatal("delete foreign hasOne child: want error")
	}
	var bio string
	if err := db.QueryRow(`SELECT bio FROM profiles WHERE id = 2`).Scan(&bio); err != nil || bio != "foreign" {
		t.Fatalf("foreign hasOne child mutated: bio=%q err=%v", bio, err)
	}
	if err := repo.UpdateRelated(ctx, rc, "1", map[string]any{"bio": "renamed"}); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteRelated(ctx, rc, "1"); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM profiles WHERE id = 1`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("owned hasOne child not deleted: count=%d err=%v", n, err)
	}
}

func TestRelationRepositoryMorphTo(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, subject_type TEXT, subject_id INTEGER)`,
		`CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT)`,
		`INSERT INTO posts (id, title) VALUES (1, 'First'), (2, 'Second')`,
		`INSERT INTO comments (id, body, subject_type, subject_id) VALUES (1, 'c1', 'App\Post', 1), (2, 'c2', 'App\Other', 1), (3, 'c3', 'App\Post', 2)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	m := RelationManager{Kind: "morphTo", RelatedTable: "posts", ForeignKey: "subject_id", MorphName: "subject", LabelField: "title"}
	relatedRes := &Resource{Resource: "posts", Table: "posts", ModelClass: "App\\Post", Form: &FormSchema{Fields: map[string]FieldSchema{
		"title": {Type: "text"},
	}}}
	rc := RelationContext{
		Manager: &m, Owner: &Resource{Resource: "comments", Table: "comments", ModelClass: "App\\Comment"},
		OwnerID: "1", Related: relatedRes,
	}

	// belongsTo-like read through the owner's morph id, scoped by morph type.
	got, err := repo.Related(ctx, rc)
	if err != nil || len(got) != 1 || toString(got[0]["title"]) != "First" {
		t.Fatalf("morphTo related=%v err=%v", got, err)
	}
	// Same id, other morph type: the type column must scope the read.
	other := rc
	other.OwnerID = "2"
	if got, err = repo.Related(ctx, other); err != nil || len(got) != 0 {
		t.Fatalf("morphTo wrong type related=%v err=%v", got, err)
	}
	// Without a known type value nothing may be resolved by id alone: a read
	// could return (and an update/delete could mutate) a row of another morph
	// type, so every operation is refused.
	untyped := rc
	untyped.Related = &Resource{Resource: "posts", Table: "posts"}
	if got, err = repo.Related(ctx, untyped); err == nil {
		t.Fatalf("morphTo untyped related=%v, want error", got)
	}
	if err := repo.UpdateRelated(ctx, untyped, "1", map[string]any{"title": "x"}); err == nil {
		t.Fatal("morphTo untyped update: want error")
	}
	if err := repo.DeleteRelated(ctx, untyped, "1"); err == nil {
		t.Fatal("morphTo untyped delete: want error")
	}

	// Ownership: owner 1 points at post 1 only.
	if err := repo.UpdateRelated(ctx, rc, "2", map[string]any{"title": "stolen"}); err == nil {
		t.Fatal("update morphTo row not referenced by owner: want error")
	}
	if err := repo.UpdateRelated(ctx, rc, "1", map[string]any{"title": "Renamed"}); err != nil {
		t.Fatal(err)
	}

	// Attach rewrites the polymorphic pair on the owner; detach clears it.
	if err := repo.Attach(ctx, rc, "2", nil); err != nil {
		t.Fatal(err)
	}
	var typ string
	var id int
	if err := db.QueryRow(`SELECT subject_type, subject_id FROM comments WHERE id = 1`).Scan(&typ, &id); err != nil || typ != "App\\Post" || id != 2 {
		t.Fatalf("morphTo attach type=%q id=%d err=%v", typ, id, err)
	}
	if err := repo.Detach(ctx, rc, "2"); err != nil {
		t.Fatal(err)
	}
	var typNull, idNull any
	if err := db.QueryRow(`SELECT subject_type, subject_id FROM comments WHERE id = 1`).Scan(&typNull, &idNull); err != nil || typNull != nil || idNull != nil {
		t.Fatalf("morphTo detach type=%v id=%v err=%v", typNull, idNull, err)
	}

	// Attach without a resolvable morph type is an explicit error, not a
	// half-written pair.
	if err := repo.Attach(ctx, untyped, "1", nil); err == nil {
		t.Fatal("morphTo attach without type: want error")
	}

	// Creating a morphTo target through the relation is rejected explicitly.
	if _, err := repo.CreateRelated(ctx, rc, map[string]any{"title": "New"}); err == nil || !strings.Contains(err.Error(), "morphTo") {
		t.Fatalf("morphTo create error = %v, want explicit morphTo message", err)
	}
}

func TestRelationRepositoryMorphToDerivesIDColumnFromMorphName(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, subject_type TEXT, subject_id INTEGER)`,
		`CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT)`,
		`INSERT INTO posts (id, title) VALUES (7, 'Seventh')`,
		`INSERT INTO comments (id, subject_type, subject_id) VALUES (1, 'App\Post', 7)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	// foreignKey omitted: <morphName>_id is used.
	m := RelationManager{Kind: "morphTo", RelatedTable: "posts", MorphName: "subject", LabelField: "title"}
	rc := RelationContext{
		Manager: &m, Owner: &Resource{Resource: "comments", Table: "comments"},
		OwnerID: "1", Related: &Resource{Resource: "posts", Table: "posts", ModelClass: "App\\Post"},
	}
	got, err := repo.Related(context.Background(), rc)
	if err != nil || len(got) != 1 || toString(got[0]["title"]) != "Seventh" {
		t.Fatalf("derived morphTo related=%v err=%v", got, err)
	}
}

// A morphTo without morphName has no type column: reads and attach must
// refuse instead of addressing the related row by id alone.
func TestRelationRepositoryMorphToWithoutMorphNameRefused(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, subject_id INTEGER)`,
		`CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT)`,
		`INSERT INTO posts (id, title) VALUES (1, 'First')`,
		`INSERT INTO comments (id, subject_id) VALUES (1, 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "morphTo", RelatedTable: "posts", ForeignKey: "subject_id"}
	rc := RelationContext{
		Manager: &m,
		Owner:   &Resource{Resource: "comments", Table: "comments"},
		OwnerID: "1",
		Related: &Resource{Resource: "posts", Table: "posts", ModelClass: "App\\Post"},
	}
	ctx := context.Background()
	if _, err := repo.Related(ctx, rc); err == nil {
		t.Fatal("morphTo read without morphName: want error")
	}
	if err := repo.Attach(ctx, rc, "1", nil); err == nil {
		t.Fatal("morphTo attach without morphName: want error")
	}
}

// Pivot values go through the same binding as column values: a structured
// pivot payload (array/object) must be stored as JSON text instead of being
// handed to the driver raw.
func TestRelationRepositoryPivotBindValues(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, meta JSON)`,
		`INSERT INTO tags (id, name) VALUES (1, 'North')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "tags", LabelField: "name", ValueField: "id",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id",
		PivotFields: []FieldSchema{{Name: "meta", Type: "repeater"}}}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "1"}
	ctx := context.Background()

	if err := repo.Attach(ctx, rc, "1", map[string]any{"meta": []any{"a", "b"}}); err != nil {
		t.Fatalf("attach with a structured pivot value: %v", err)
	}
	var raw string
	if err := db.QueryRow(`SELECT meta FROM todo_tag WHERE todo_id = 1 AND tag_id = 1`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != `["a","b"]` {
		t.Fatalf("attached pivot meta = %q, want JSON text", raw)
	}

	if err := repo.UpdatePivot(ctx, rc, "1", map[string]any{"meta": map[string]any{"x": float64(1)}}); err != nil {
		t.Fatalf("update pivot with a structured value: %v", err)
	}
	if err := db.QueryRow(`SELECT meta FROM todo_tag WHERE todo_id = 1 AND tag_id = 1`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != `{"x":1}` {
		t.Fatalf("updated pivot meta = %q, want JSON text", raw)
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

// Related rows are JSON-decoded like top-level records: a repeater/taglist
// column must reach the relation manager UI as an array, not JSON text.
func TestRelationRepositoryDecodesRelatedJSON(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE articles (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT, blocks JSON)`,
		`CREATE TABLE notes (id INTEGER PRIMARY KEY AUTOINCREMENT, article_id INTEGER, body TEXT, tags JSON)`,
		`INSERT INTO articles (id, title, blocks) VALUES (1, 'A', '[{"type":"hero"}]')`,
		`INSERT INTO notes (id, article_id, body, tags) VALUES (1, 1, 'n', '["a","b"]')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	ctx := context.Background()
	articles := &Resource{Resource: "articles", Table: "articles", ModelClass: "App\\Article", Form: &FormSchema{Fields: map[string]FieldSchema{
		"title":  {Type: "text"},
		"blocks": {Type: "repeater"},
	}}}
	notes := &Resource{Resource: "notes", Table: "notes", Form: &FormSchema{Fields: map[string]FieldSchema{
		"body": {Type: "text"},
		"tags": {Type: "taglist"},
	}}}

	// hasMany child rows.
	m := RelationManager{Kind: "hasMany", RelatedTable: "notes", ForeignKey: "article_id"}
	rows, err := repo.Related(ctx, RelationContext{Manager: &m, Owner: articles, OwnerID: "1", Related: notes})
	if err != nil || len(rows) != 1 {
		t.Fatalf("hasMany related=%v err=%v", rows, err)
	}
	if _, ok := rows[0]["tags"].([]any); !ok {
		t.Fatalf("hasMany tags = %T, want []any", rows[0]["tags"])
	}

	// belongsTo row.
	bm := RelationManager{Kind: "belongsTo", RelatedTable: "articles", ForeignKey: "article_id"}
	rows, err = repo.Related(ctx, RelationContext{Manager: &bm, Owner: notes, OwnerID: "1", Related: articles})
	if err != nil || len(rows) != 1 {
		t.Fatalf("belongsTo related=%v err=%v", rows, err)
	}
	if _, ok := rows[0]["blocks"].([]any); !ok {
		t.Fatalf("belongsTo blocks = %T, want []any", rows[0]["blocks"])
	}

	// morphTo row.
	if _, err := db.Exec(`ALTER TABLE notes ADD COLUMN subject_type TEXT`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`ALTER TABLE notes ADD COLUMN subject_id INTEGER`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE notes SET subject_type = 'App\Article', subject_id = 1 WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	mm := RelationManager{Kind: "morphTo", RelatedTable: "articles", MorphName: "subject"}
	rows, err = repo.Related(ctx, RelationContext{Manager: &mm, Owner: notes, OwnerID: "1", Related: articles})
	if err != nil || len(rows) != 1 {
		t.Fatalf("morphTo related=%v err=%v", rows, err)
	}
	if _, ok := rows[0]["blocks"].([]any); !ok {
		t.Fatalf("morphTo blocks = %T, want []any", rows[0]["blocks"])
	}
}

// Preloaded belongsTo rows (list columns like author.name) are decoded too: the
// repository resolves the related schema through the loader.
func TestRepositoryPreloadDecodesJSON(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE authors (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, blocks JSON)`,
		`INSERT INTO authors (id, name, blocks) VALUES (1, 'Ada', '[{"type":"bio"}]')`,
		`ALTER TABLE todos ADD COLUMN author_id INTEGER`,
		`INSERT INTO todos (id, serial, author_id) VALUES (1, 'T1', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	yaml := `
resource: authors
table: authors
label: Authors
form:
  fields:
    name:
      type: text
    blocks:
      type: repeater
`
	if err := os.WriteFile(filepath.Join(dir, "authors.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	repo := NewSQLRepository(db, DialectMySQL)
	repo.Schemas = loader
	res := &Resource{Resource: "todos", Table: "todos", List: &ListSchema{Columns: []Column{
		{Name: "id"}, {Name: "author.name"},
	}}}
	rows, _, err := repo.List(context.Background(), res, ListQuery{Page: 1, PerPage: 15, Filters: map[string]string{}})
	if err != nil || len(rows) != 1 {
		t.Fatalf("list rows=%v err=%v", rows, err)
	}
	author, ok := rows[0]["author"].(map[string]any)
	if !ok {
		t.Fatalf("author = %T, want preloaded map", rows[0]["author"])
	}
	if _, ok := author["blocks"].([]any); !ok {
		t.Fatalf("preloaded blocks = %T, want []any", author["blocks"])
	}
}

// Pivot values are written as JSON text (bindValue), so the read path must
// decode them back by field type: a repeater pivot arrives at the UI as an
// array, a scalar pivot stays scalar.
func TestRelationRepositoryPivotJSONValues(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_tag (todo_id INTEGER, tag_id INTEGER, meta TEXT, weight INTEGER)`,
		`INSERT INTO tags (id, name) VALUES (1, 'urgent'), (2, 'later')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "tags", LabelField: "name", ValueField: "id",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id",
		PivotFields: []FieldSchema{
			{Name: "meta", Type: "repeater"},
			{Name: "weight", Type: "number"},
		}}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "10"}
	ctx := context.Background()

	// Write the pivot through Attach (JSON text in the column) and read it back.
	if err := repo.Attach(ctx, rc, "1", map[string]any{"meta": []any{"a", "b"}, "weight": 5}); err != nil {
		t.Fatal(err)
	}
	rows, err := repo.Related(ctx, rc)
	if err != nil || len(rows) != 1 {
		t.Fatalf("related rows=%v err=%v", rows, err)
	}
	pivot, ok := rows[0]["_pivot"].(map[string]any)
	if !ok {
		t.Fatalf("_pivot = %T, want map", rows[0]["_pivot"])
	}
	if got, ok := pivot["meta"].([]any); !ok || len(got) != 2 {
		t.Fatalf("repeater pivot = %T %v, want []any of 2", pivot["meta"], pivot["meta"])
	}
	if toString(pivot["weight"]) != "5" {
		t.Fatalf("scalar pivot = %#v, want 5", pivot["weight"])
	}
	if _, leaked := rows[0]["__pivot_meta"]; leaked {
		t.Fatal("internal pivot alias leaked into the record")
	}
}

// CreateRelated must not leave a related row behind when a later step of the
// same operation fails: the insert and the pivot attach run in one transaction.
func TestRelationRepositoryCreateRelatedRollsBackOnAttachError(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	// todo_tag is intentionally missing: Attach fails after the tag insert.
	repo := NewSQLRepository(db, DialectMySQL)
	m := RelationManager{Kind: "belongsToMany", RelatedTable: "tags", LabelField: "name", ValueField: "id",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id"}
	rc := RelationContext{Manager: &m, Owner: &Resource{Resource: "todos", Table: "todos"}, OwnerID: "1",
		Related: &Resource{Resource: "tags", Table: "tags", Form: &FormSchema{Fields: map[string]FieldSchema{
			"name": {Type: "text"},
		}}}}
	if _, err := repo.CreateRelated(context.Background(), rc, map[string]any{"name": "orphan"}); err == nil {
		t.Fatal("create related with a missing pivot table: want error")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM tags`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("related row survived a failed attach: count=%d err=%v", n, err)
	}
}
