package laravelgo

import "testing"

// FormValidate hooks run in registration order: wildcard hooks first, then
// resource-specific ones, and their messages merge into one field -> messages
// map.
func TestFormValidateHookMergesAndScopes(t *testing.T) {
	h := NewHooks()
	h.FormValidate("*", func(res *Resource, data map[string]any, mode string) map[string][]string {
		return map[string][]string{"serial": {"wildcard:" + mode}}
	})
	h.FormValidate("todos", func(res *Resource, data map[string]any, mode string) map[string][]string {
		if res.Resource != "todos" {
			t.Errorf("hook resource = %q", res.Resource)
		}
		if data["serial"] == "DUPLICATE" {
			return map[string][]string{"serial": {"Серийный номер уже занят."}}
		}
		if data["serial"] == "EMPTY-MSG" {
			return map[string][]string{"serial": {}}
		}
		return nil
	})

	errs := h.RunFormValidation(&Resource{Resource: "todos"}, map[string]any{"serial": "DUPLICATE"}, "create")
	if len(errs["serial"]) != 2 || errs["serial"][0] != "wildcard:create" || errs["serial"][1] != "Серийный номер уже занят." {
		t.Fatalf("merged errors = %#v", errs)
	}

	// A valid value passes the custom rule; only the wildcard hook remains.
	errs = h.RunFormValidation(&Resource{Resource: "todos"}, map[string]any{"serial": "SN-1"}, "create")
	if len(errs["serial"]) != 1 || errs["serial"][0] != "wildcard:create" {
		t.Fatalf("valid value got extra errors: %#v", errs)
	}

	// An empty message list does not add an error entry.
	errs = h.RunFormValidation(&Resource{Resource: "todos"}, map[string]any{"serial": "EMPTY-MSG"}, "create")
	if len(errs["serial"]) != 1 || errs["serial"][0] != "wildcard:create" {
		t.Fatalf("empty message list leaked into errors: %#v", errs)
	}

	// Resource-scoped hooks do not run for other resources; the mode is passed.
	errs = h.RunFormValidation(&Resource{Resource: "other"}, map[string]any{}, "update")
	if len(errs["serial"]) != 1 || errs["serial"][0] != "wildcard:update" {
		t.Fatalf("resource scoping broken: %#v", errs)
	}

	// A nil resource (no loader match) must not panic.
	if errs := h.RunFormValidation(nil, nil, "create"); len(errs) != 0 {
		t.Fatalf("nil resource errors = %#v", errs)
	}
}

// Validation hook targets take part in the unknown-resource warning.
func TestFormValidateHookTarget(t *testing.T) {
	h := NewHooks()
	h.FormValidate("todos", func(*Resource, map[string]any, string) map[string][]string { return nil })
	found := false
	for _, name := range h.Targets() {
		if name == "todos" {
			found = true
		}
	}
	if !found {
		t.Fatalf("validation hook target missing from Targets: %v", h.Targets())
	}
}
