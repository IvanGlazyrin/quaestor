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
