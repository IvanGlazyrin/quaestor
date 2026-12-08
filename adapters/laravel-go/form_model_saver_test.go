package laravelgo

import (
	"context"
	"reflect"
	"testing"
)

func TestSaveFormLifecycleOrder(t *testing.T) {
	repo := &fakeRepo{}
	hooks := NewHooks()
	var order []string
	res := &Resource{Resource: "todos", Table: "todos", Label: "Todos"}

	hooks.FormBeforeSave("todos", func(res *Resource, data map[string]any) {
		order = append(order, "formBeforeSave")
		data["title"] = "normalized"
	})
	hooks.FormBeforeCreate("todos", func(res *Resource, data map[string]any) {
		order = append(order, "formBeforeCreate")
	})
	hooks.FormAfterSaveRelations("todos", func(res *Resource, id any, data map[string]any) {
		order = append(order, "formAfterSaveRelations")
	})
	hooks.FormAfterSave("todos", func(res *Resource, id any, data map[string]any) {
		order = append(order, "formAfterSave")
	})
	hooks.FormAfterCreate("todos", func(res *Resource, id any, data map[string]any) {
		order = append(order, "formAfterCreate")
	})

	id, err := SaveForm(context.Background(), repo, hooks, res, map[string]any{"title": "raw", "_tmp": "x", "no_save": NO_SAVE_DATA}, SaveCreate, "")
	if err != nil {
		t.Fatalf("SaveForm: %v", err)
	}
	if id != 1 {
		t.Fatalf("id=%v", id)
	}
	if repo.created["title"] != "normalized" {
		t.Fatalf("formBeforeSave mutation not applied: %+v", repo.created)
	}
	if _, ok := repo.created["_tmp"]; ok {
		t.Fatalf("_ purge attribute saved: %+v", repo.created)
	}
	if _, ok := repo.created["no_save"]; ok {
		t.Fatalf("NO_SAVE_DATA saved: %+v", repo.created)
	}

	want := []string{"formBeforeSave", "formBeforeCreate", "formAfterSaveRelations", "formAfterSave", "formAfterCreate"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order=%v want=%v", order, want)
	}
}

func TestSaveFormSyncsBelongsToMany(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_shed (todo_id INTEGER, shed_id INTEGER, amount INTEGER)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
		`INSERT INTO todo_shed (todo_id, shed_id, amount) VALUES (1, 1, 5)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"serial": {Type: "text"},
		"sheds": {Type: "relation", RelationManager: &RelationManager{
			Kind: "belongsToMany", RelatedTable: "sheds", LabelField: "name", ValueField: "id",
			PivotTable: "todo_shed", PivotForeignKey: "todo_id", PivotRelatedKey: "shed_id",
			PivotFields: []FieldSchema{{Name: "amount", Type: "number"}},
		}},
	}}}
	repo := NewSQLRepository(db, DialectMySQL)
	id, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
		"serial": "First",
		"sheds":  []any{"2", map[string]any{"id": "1", "amount": 9}},
	}, SaveCreate, "")
	if err != nil {
		t.Fatal(err)
	}
	var amount int
	if err := db.QueryRow(`SELECT amount FROM todo_shed WHERE todo_id = ? AND shed_id = 1`, id).Scan(&amount); err != nil || amount != 9 {
		t.Fatalf("pivot amount=%d err=%v", amount, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todo_shed WHERE todo_id = ?`, id).Scan(&n); err != nil || n != 2 {
		t.Fatalf("pivot rows=%d err=%v", n, err)
	}
}

func TestSaveFormUsesNestedFormForHasManyChildren(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE todo_items (id INTEGER PRIMARY KEY AUTOINCREMENT, todo_id INTEGER, label TEXT, qty INTEGER)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"serial": {Type: "text"},
		"items": {Type: "repeater", Form: map[string]FieldSchema{
			"label": {Type: "text"},
			"qty":   {Type: "number"},
		}, RelationManager: &RelationManager{
			Kind: "hasMany", RelatedTable: "todo_items", ForeignKey: "todo_id",
		}},
	}}}
	repo := NewSQLRepository(db, DialectMySQL)
	id, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
		"serial": "First",
		"items":  []any{map[string]any{"label": "Box", "qty": 3}},
	}, SaveCreate, "")
	if err != nil {
		t.Fatal(err)
	}
	var label string
	var qty int
	if err := db.QueryRow(`SELECT label, qty FROM todo_items WHERE todo_id = ?`, id).Scan(&label, &qty); err != nil {
		t.Fatal(err)
	}
	if label != "Box" || qty != 3 {
		t.Fatalf("child label=%q qty=%d", label, qty)
	}
}

func TestSaveFormAttachesBelongsToID(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
		`ALTER TABLE todos ADD COLUMN shed_id INTEGER`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"serial": {Type: "text"},
		"shed": {Type: "relation", RelationManager: &RelationManager{
			Kind: "belongsTo", RelatedTable: "sheds", ForeignKey: "shed_id", LabelField: "name", ValueField: "id",
		}},
	}}}
	repo := NewSQLRepository(db, DialectMySQL)
	for i, raw := range []any{"2", map[string]any{"id": "1"}} {
		id, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
			"serial": "First",
			"shed":   raw,
		}, SaveCreate, "")
		if err != nil {
			t.Fatal(err)
		}
		var fk int
		if err := db.QueryRow(`SELECT shed_id FROM todos WHERE id = ?`, id).Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if want := 2 - i; fk != want {
			t.Fatalf("shed_id=%d want=%d (id=%v)", fk, want, id)
		}
	}
}

func TestSaveFormRollsBackParentOnRelationError(t *testing.T) {
	db := openTestDB(t)
	if _, err := db.Exec(`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`); err != nil {
		t.Fatal(err)
	}
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"serial": {Type: "text"},
		"sheds": {Type: "relation", RelationManager: &RelationManager{
			Kind: "belongsToMany", RelatedTable: "sheds", LabelField: "name", ValueField: "id",
			PivotTable: "missing_todo_shed", PivotForeignKey: "todo_id", PivotRelatedKey: "shed_id",
		}},
	}}}
	repo := NewSQLRepository(db, DialectMySQL)
	id, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
		"serial": "First",
		"sheds":  []any{"1"},
	}, SaveCreate, "")
	if err == nil {
		t.Fatalf("want relation sync error, id=%v", id)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todos`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("parent not rolled back: rows=%d err=%v", n, err)
	}
}

func TestSaveFormSavesHasManyChildren(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE todo_items (id INTEGER PRIMARY KEY AUTOINCREMENT, todo_id INTEGER, title TEXT)`,
		`INSERT INTO todos (id, serial) VALUES (1, 'Todo')`,
		`INSERT INTO todo_items (id, todo_id, title) VALUES (5, 1, 'old')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	itemRes := &Resource{Resource: "todo_items", Table: "todo_items", Form: &FormSchema{Fields: map[string]FieldSchema{
		"title":   {Type: "text"},
		"todo_id": {Type: "number"},
	}}}
	mgr := &RelationManager{
		Kind: "hasMany", Resource: "todo_items", RelatedTable: "todo_items",
		ForeignKey: "todo_id", LabelField: "title",
	}
	// The related schema is normally resolved by the controller; check the
	// schema-based whitelist directly here.
	rc := RelationContext{Manager: mgr, Related: itemRes}
	if safe := rc.relatedSafeColumns(); !safe["title"] || !safe["todo_id"] {
		t.Fatalf("related safe columns=%v", safe)
	}
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"serial": {Type: "text"},
		"items": {Type: "repeater", Form: map[string]FieldSchema{"title": {Type: "text"}}, RelationManager: mgr},
	}}}
	repo := NewSQLRepository(db, DialectMySQL)
	if _, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
		"serial": "Todo",
		"items": []any{
			map[string]any{"id": "5", "title": "updated"},
			map[string]any{"title": "new"},
		},
	}, SaveUpdate, "1"); err != nil {
		t.Fatal(err)
	}
	var title string
	if err := db.QueryRow(`SELECT title FROM todo_items WHERE id = 5`).Scan(&title); err != nil || title != "updated" {
		t.Fatalf("updated title=%q err=%v", title, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM todo_items WHERE todo_id = 1`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("items=%d err=%v", n, err)
	}
	var newTitle string
	var newFK int
	if err := db.QueryRow(`SELECT title, todo_id FROM todo_items WHERE id <> 5`).Scan(&newTitle, &newFK); err != nil || newTitle != "new" || newFK != 1 {
		t.Fatalf("new child title=%q todo_id=%d err=%v", newTitle, newFK, err)
	}
}

func TestSaveFormSavesHasManyChildrenWithoutRelatedSchema(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE notes (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT)`,
		`CREATE TABLE note_tags (id INTEGER PRIMARY KEY AUTOINCREMENT, note_id INTEGER, label TEXT)`,
		`INSERT INTO notes (id, title) VALUES (1, 'Note')`,
		`INSERT INTO note_tags (id, note_id, label) VALUES (7, 1, 'old')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// No nested Form: saveRelations cannot synthesize a related schema, so the
	// declared label/FK columns must be enough for create and update.
	res := &Resource{Resource: "notes", Table: "notes", Form: &FormSchema{Fields: map[string]FieldSchema{
		"title": {Type: "text"},
		"tags": {Type: "repeater", RelationManager: &RelationManager{
			Kind: "hasMany", RelatedTable: "note_tags", ForeignKey: "note_id", LabelField: "label",
		}},
	}}}
	repo := NewSQLRepository(db, DialectMySQL)
	if _, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
		"title": "Note",
		"tags": []any{
			map[string]any{"id": "7", "label": "updated", "note_id": "999"},
			map[string]any{"label": "new", "note_id": "999"},
		},
	}, SaveUpdate, "1"); err != nil {
		t.Fatal(err)
	}
	var label string
	var ownerID int
	if err := db.QueryRow(`SELECT label, note_id FROM note_tags WHERE id = 7`).Scan(&label, &ownerID); err != nil || label != "updated" || ownerID != 1 {
		t.Fatalf("updated label=%q note_id=%d err=%v", label, ownerID, err)
	}
	var newLabel string
	var newFK int
	if err := db.QueryRow(`SELECT label, note_id FROM note_tags WHERE id <> 7`).Scan(&newLabel, &newFK); err != nil || newLabel != "new" || newFK != 1 {
		t.Fatalf("new child label=%q note_id=%d err=%v", newLabel, newFK, err)
	}
}

func TestSaveFormSavesMorphManyChildrenWithoutRelatedSchema(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, commentable_type TEXT, commentable_id INTEGER)`,
		`INSERT INTO comments (id, body, commentable_type, commentable_id) VALUES (3, 'old', 'App\Post', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res := &Resource{Resource: "posts", Table: "posts", ModelClass: "App\\Post", Form: &FormSchema{Fields: map[string]FieldSchema{
		"comments": {Type: "repeater", RelationManager: &RelationManager{
			Kind: "morphMany", RelatedTable: "comments", ForeignKey: "commentable_id",
			MorphName: "commentable", LabelField: "body",
		}},
	}}}
	repo := NewSQLRepository(db, DialectMySQL)
	if _, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
		"comments": []any{
			map[string]any{"id": "3", "body": "updated", "commentable_type": "evil", "commentable_id": "999"},
			map[string]any{"body": "new", "commentable_type": "evil"},
		},
	}, SaveUpdate, "1"); err != nil {
		t.Fatal(err)
	}
	var body, morphType string
	var morphID int
	if err := db.QueryRow(`SELECT body, commentable_type, commentable_id FROM comments WHERE id = 3`).Scan(&body, &morphType, &morphID); err != nil || body != "updated" || morphType != "App\\Post" || morphID != 1 {
		t.Fatalf("updated body=%q type=%q commentable_id=%d err=%v", body, morphType, morphID, err)
	}
	var newBody, newType string
	var newFK int
	if err := db.QueryRow(`SELECT body, commentable_type, commentable_id FROM comments WHERE id <> 3`).Scan(&newBody, &newType, &newFK); err != nil || newBody != "new" || newType != "App\\Post" || newFK != 1 {
		t.Fatalf("new child body=%q type=%q commentable_id=%d err=%v", newBody, newType, newFK, err)
	}
}

func TestSaveFormCannotUpdateChildOfAnotherOwner(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE todo_items (id INTEGER PRIMARY KEY AUTOINCREMENT, todo_id INTEGER, title TEXT)`,
		`INSERT INTO todo_items (id, todo_id, title) VALUES (9, 2, 'foreign')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"items": {Type: "repeater", RelationManager: &RelationManager{
			Kind: "hasMany", RelatedTable: "todo_items", ForeignKey: "todo_id", LabelField: "title",
		}},
	}}}
	_, err := SaveForm(context.Background(), NewSQLRepository(db, DialectMySQL), NewHooks(), res, map[string]any{
		"items": []any{map[string]any{"id": "9", "title": "stolen"}},
	}, SaveUpdate, "1")
	if err == nil {
		t.Fatal("want error updating a child of another owner")
	}
	var title string
	if err := db.QueryRow(`SELECT title FROM todo_items WHERE id = 9`).Scan(&title); err != nil || title != "foreign" {
		t.Fatalf("foreign child title=%q err=%v", title, err)
	}
}

func TestSaveFormCannotUpdateChildOfAnotherMorphType(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE comments (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT, commentable_type TEXT, commentable_id INTEGER)`,
		`INSERT INTO comments (id, body, commentable_type, commentable_id) VALUES (9, 'foreign', 'App\Other', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res := &Resource{Resource: "posts", Table: "posts", ModelClass: "App\\Post", Form: &FormSchema{Fields: map[string]FieldSchema{
		"comments": {Type: "repeater", RelationManager: &RelationManager{
			Kind: "morphMany", RelatedTable: "comments", ForeignKey: "commentable_id",
			MorphName: "commentable", LabelField: "body",
		}},
	}}}
	_, err := SaveForm(context.Background(), NewSQLRepository(db, DialectMySQL), NewHooks(), res, map[string]any{
		"comments": []any{map[string]any{"id": "9", "body": "stolen"}},
	}, SaveUpdate, "1")
	if err == nil {
		t.Fatal("want error updating a child of another morph type")
	}
	var body string
	if err := db.QueryRow(`SELECT body FROM comments WHERE id = 9`).Scan(&body); err != nil || body != "foreign" {
		t.Fatalf("foreign child body=%q err=%v", body, err)
	}
}

func TestSaveFormReSavesUnchangedChildWithMySQLStyleRowCount(t *testing.T) {
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE todo_items (id INTEGER PRIMARY KEY AUTOINCREMENT, todo_id INTEGER, title TEXT)`,
		`INSERT INTO todo_items (id, todo_id, title) VALUES (7, 1, 'old')`,
		// SQLite reports 0 affected rows for an update through an INSTEAD OF
		// trigger, like MySQL reports 0 changed rows for an idempotent update.
		`CREATE VIEW todo_items_v AS SELECT * FROM todo_items`,
		`CREATE TRIGGER todo_items_v_upd INSTEAD OF UPDATE ON todo_items_v BEGIN
			UPDATE todo_items SET title = NEW.title WHERE id = OLD.id;
		END`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	res := &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"items": {Type: "repeater", Form: map[string]FieldSchema{"title": {Type: "text"}}, RelationManager: &RelationManager{
			Kind: "hasMany", RelatedTable: "todo_items_v", ForeignKey: "todo_id", LabelField: "title",
		}},
	}}}
	_, err := SaveForm(context.Background(), NewSQLRepository(db, DialectMySQL), NewHooks(), res, map[string]any{
		"items": []any{map[string]any{"id": "7", "title": "old"}},
	}, SaveUpdate, "1")
	if err != nil {
		t.Fatalf("idempotent re-save failed: %v", err)
	}
	var title string
	if err := db.QueryRow(`SELECT title FROM todo_items WHERE id = 7`).Scan(&title); err != nil || title != "old" {
		t.Fatalf("title=%q err=%v", title, err)
	}
}

func pivotFormResource() *Resource {
	return &Resource{Resource: "todos", Table: "todos", Form: &FormSchema{Fields: map[string]FieldSchema{
		"serial": {Type: "text"},
		"sheds": {Type: "relation", RelationManager: &RelationManager{
			Kind: "belongsToMany", RelatedTable: "sheds", LabelField: "name", ValueField: "id",
			PivotTable: "todo_shed", PivotForeignKey: "todo_id", PivotRelatedKey: "shed_id",
			PivotFields: []FieldSchema{{Name: "amount", Type: "number"}},
		}},
	}}}
}

func pivotPayloadDB(t *testing.T) *SQLRepository {
	t.Helper()
	db := openTestDB(t)
	for _, q := range []string{
		`CREATE TABLE sheds (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT)`,
		`CREATE TABLE todo_shed (todo_id INTEGER, shed_id INTEGER, amount INTEGER)`,
		`INSERT INTO todos (id, serial) VALUES (1, 'Todo')`,
		`INSERT INTO sheds (id, name) VALUES (1, 'North'), (2, 'South')`,
		`INSERT INTO todo_shed (todo_id, shed_id, amount) VALUES (1, 1, 5)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return NewSQLRepository(db, DialectMySQL)
}

func attachedShedIDs(t *testing.T, db *SQLRepository, ownerID any) []int {
	t.Helper()
	rows, err := db.DB.Query(`SELECT shed_id FROM todo_shed WHERE todo_id = ? ORDER BY shed_id`, ownerID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestSaveFormSyncsPivotStringSliceAndScalarPayloads(t *testing.T) {
	cases := []struct {
		name    string
		payload any
	}{
		{"[]string", []string{"2"}},
		{"string scalar", "2"},
		{"int scalar", 2},
		{"float64 scalar", float64(2)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := pivotPayloadDB(t)
			res := pivotFormResource()
			if _, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
				"serial": "Todo",
				"sheds":  tc.payload,
			}, SaveUpdate, "1"); err != nil {
				t.Fatalf("SaveForm payload %T %v: %v", tc.payload, tc.payload, err)
			}
			if got := attachedShedIDs(t, repo, "1"); !reflect.DeepEqual(got, []int{2}) {
				t.Fatalf("pivot shed ids=%v want [2] (must not detach all)", got)
			}
		})
	}
}

func TestSaveFormRejectsUnsupportedPivotPayloadShape(t *testing.T) {
	cases := []struct {
		name    string
		payload any
	}{
		{"map", map[string]any{"unexpected": "x"}},
		{"[]int", []int{2}},
		{"bool", true},
		{"nil", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := pivotPayloadDB(t)
			res := pivotFormResource()
			if _, err := SaveForm(context.Background(), repo, NewHooks(), res, map[string]any{
				"serial": "Todo",
				"sheds":  tc.payload,
			}, SaveUpdate, "1"); err == nil {
				t.Fatalf("SaveForm payload %T %v: want error", tc.payload, tc.payload)
			}
			if got := attachedShedIDs(t, repo, "1"); !reflect.DeepEqual(got, []int{1}) {
				t.Fatalf("pivot shed ids=%v want [1] unchanged", got)
			}
		})
	}
}

func TestDeleteFormCallsFormAfterDelete(t *testing.T) {
	repo := &fakeRepo{}
	hooks := NewHooks()
	var called bool
	hooks.FormAfterDelete("todos", func(res *Resource, id any) { called = true })

	if err := DeleteForm(context.Background(), repo, hooks, &Resource{Resource: "todos"}, "1"); err != nil {
		t.Fatalf("DeleteForm: %v", err)
	}
	if !called {
		t.Fatal("formAfterDelete not called")
	}
}
