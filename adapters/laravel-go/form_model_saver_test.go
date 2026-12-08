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
