package laravelgo

import (
	"strings"
	"testing"
)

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
		if data["serial"] == "BLANK-MSG" {
			return map[string][]string{"serial": {"", "  "}}
		}
		return nil
	})

	errs, err := h.RunFormValidation(&Resource{Resource: "todos"}, map[string]any{"serial": "DUPLICATE"}, "create")
	if err != nil {
		t.Fatal(err)
	}
	if len(errs["serial"]) != 2 || errs["serial"][0] != "wildcard:create" || errs["serial"][1] != "Серийный номер уже занят." {
		t.Fatalf("merged errors = %#v", errs)
	}

	// A valid value passes the custom rule; only the wildcard hook remains.
	errs, _ = h.RunFormValidation(&Resource{Resource: "todos"}, map[string]any{"serial": "SN-1"}, "create")
	if len(errs["serial"]) != 1 || errs["serial"][0] != "wildcard:create" {
		t.Fatalf("valid value got extra errors: %#v", errs)
	}

	// An empty message list does not add an error entry.
	errs, _ = h.RunFormValidation(&Resource{Resource: "todos"}, map[string]any{"serial": "EMPTY-MSG"}, "create")
	if len(errs["serial"]) != 1 || errs["serial"][0] != "wildcard:create" {
		t.Fatalf("empty message list leaked into errors: %#v", errs)
	}

	// Blank strings are not messages either: []string{""} used to produce a 422
	// with an empty text.
	errs, _ = h.RunFormValidation(&Resource{Resource: "todos"}, map[string]any{"serial": "BLANK-MSG"}, "create")
	if len(errs["serial"]) != 1 || errs["serial"][0] != "wildcard:create" {
		t.Fatalf("blank messages leaked into errors: %#v", errs)
	}

	// Resource-scoped hooks do not run for other resources; the mode is passed.
	errs, _ = h.RunFormValidation(&Resource{Resource: "other"}, map[string]any{}, "update")
	if len(errs["serial"]) != 1 || errs["serial"][0] != "wildcard:update" {
		t.Fatalf("resource scoping broken: %#v", errs)
	}

	// A nil resource (no loader match) must not panic.
	if errs, err := h.RunFormValidation(nil, nil, "create"); err != nil || len(errs) != 0 {
		t.Fatalf("nil resource errors = %#v err=%v", errs, err)
	}
}

// A panicking hook is third-party code: it must be recovered and reported as an
// error (the controller answers 500), not crash the request.
func TestFormValidateHookPanicIsRecovered(t *testing.T) {
	h := NewHooks()
	h.FormValidate("todos", func(*Resource, map[string]any, string) map[string][]string {
		panic("boom")
	})
	errs, err := h.RunFormValidation(&Resource{Resource: "todos"}, nil, "create")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("panic not reported: err=%v errs=%#v", err, errs)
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
