package laravelgo

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOctoberAliasesAndFieldSuffixesLoad(t *testing.T) {
	dir := t.TempDir()
	yaml := `
resource: todos
table: todos
label: Todos
form:
  fields:
    id@update:
      type: text
      cssClass: hidden
    note@create:
      type: text
    tag@tab:
      type: text
    body@vendor:
      type: partial
      path: $/x/_body.htm
    misc@custom:
      type: text
    name:
      type: dropdown
      span: auto
      readOnly: false
      required: true
      options:
        open: Open
        done: Done
    when:
      type: datepicker
      mode: time
      format: H:i
    sec:
      type: section
      label: Details
    numbers:
      type: repeater
      prompt: Add
      form:
        fields:
          value:
            type: number
`
	if err := os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatalf("load October aliases: %v", err)
	}
	res, ok := l.Get("todos")
	if !ok {
		t.Fatal("not loaded")
	}
	fields := res.Form.Fields

	if _, exists := fields["id@update"]; exists {
		t.Fatal("@update suffix not stripped")
	}
	if fields["id"].Type != "text" || !fields["id"].HiddenOnCreate || fields["id"].HiddenOnUpdate {
		t.Fatalf("@update semantics: %+v", fields["id"])
	}
	if fields["note"].Type != "text" || !fields["note"].CreateOnly || fields["note"].UpdateOnly {
		t.Fatalf("@create semantics: %+v", fields["note"])
	}
	if fields["tag"].Type != "text" || fields["tag"].Tab == "" {
		t.Fatalf("@tab semantics: %+v", fields["tag"])
	}
	if fields["body"].Type != "partial" || !fields["body"].Vendor {
		t.Fatalf("@vendor semantics: %+v", fields["body"])
	}
	if fields["misc"].Type != "text" || fields["misc"].CustomSuffix != "custom" {
		t.Fatalf("@... semantics: %+v", fields["misc"])
	}

	name := fields["name"]
	if name.Type != "select" || name.Span != "auto" || name.ReadOnly || name.Readonly || !name.Required {
		t.Fatalf("dropdown/span/readOnly/required: %+v", name)
	}
	if len(name.Options) != 2 || name.Options[0].Value != "done" || name.Options[1].Label != "Open" {
		t.Fatalf("dropdown options map: %+v", name.Options)
	}
	if name.Rules != "required" {
		t.Fatalf("required rule: %q", name.Rules)
	}

	if fields["when"].Type != "time" || fields["when"].Mode != "time" || fields["when"].Format != "H:i" {
		t.Fatalf("datepicker mode/format: %+v", fields["when"])
	}
	if fields["sec"].Type != "section" {
		t.Fatalf("section: %+v", fields["sec"])
	}
	if fields["body"].Type != "partial" || fields["body"].Path == "" {
		t.Fatalf("partial: %+v", fields["body"])
	}
	if fields["numbers"].Type != "repeater" || fields["numbers"].Form["value"].Type != "number" || fields["numbers"].Prompt != "Add" {
		t.Fatalf("form.fields repeater: %+v", fields["numbers"])
	}
}

func TestOctoberNormalizationFixture(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "spec", "fixtures")
	yamlData, err := os.ReadFile(filepath.Join(fixtureDir, "october-normalization.yaml"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	expectedData, err := os.ReadFile(filepath.Join(fixtureDir, "october-normalization.expected.json"))
	if err != nil {
		t.Fatalf("read expected: %v", err)
	}
	var expected struct {
		Form struct {
			Fields map[string]map[string]any `json:"fields"`
		} `json:"form"`
	}
	if err := json.Unmarshal(expectedData, &expected); err != nil {
		t.Fatalf("parse expected: %v", err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "articles.yaml"), yamlData, 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	res, ok := loader.Get("articles")
	if !ok {
		t.Fatal("articles not loaded")
	}
	fields := res.Form.Fields

	for name, want := range expected.Form.Fields {
		field, ok := fields[name]
		if !ok {
			t.Fatalf("field %q missing", name)
		}
		// Project the typed Go schema onto the canonical keys the fixture
		// asserts; the Go adapter produces a subset of the TS normalizer.
		actual := map[string]any{
			"type":           field.Type,
			"span":           field.Span,
			"hiddenOnCreate": field.HiddenOnCreate,
			"hiddenOnUpdate": field.HiddenOnUpdate,
			"createOnly":     field.CreateOnly,
			"updateOnly":     field.UpdateOnly,
			"tabSuffix":      field.TabSuffix,
			"tab":            field.Tab,
			"vendor":         field.Vendor,
			"customSuffix":   field.CustomSuffix,
			"mode":           field.Mode,
			"format":         field.Format,
			"placeholder":    field.Placeholder,
			"hint":           field.Hint,
			"path":           field.Path,
			"labelField":     field.LabelField,
			"nameFrom":       field.NameFrom,
		}
		for key, wantValue := range want {
			if key == "options" {
				wantOptions, _ := wantValue.([]any)
				if len(field.Options) != len(wantOptions) {
					t.Fatalf("%s.options: got %d, want %d", name, len(field.Options), len(wantOptions))
				}
				for i, raw := range wantOptions {
					option, _ := raw.(map[string]any)
					if field.Options[i].Value != option["value"] || field.Options[i].Label != option["label"] {
						t.Fatalf("%s.options[%d] = %+v, want %v", name, i, field.Options[i], option)
					}
				}
				continue
			}
			got, exists := actual[key]
			if !exists {
				t.Fatalf("%s: key %q is not projected by the Go adapter", name, key)
			}
			if !reflect.DeepEqual(got, wantValue) {
				t.Fatalf("%s.%s = %#v, want %#v", name, key, got, wantValue)
			}
		}
	}

	for _, suffixed := range []string{"slug@update", "published@create", "meta@tab", "hero@vendor"} {
		if _, exists := fields[suffixed]; exists {
			t.Fatalf("suffix not stripped: %q", suffixed)
		}
	}
}

func TestValidateFormCreateUpdateAndRequired(t *testing.T) {
	form := &FormSchema{Fields: map[string]FieldSchema{
		"name":     {Type: "text", Required: true, Span: "adaptive"},
		"id":       {Type: "text", HiddenOnCreate: true, HiddenOnUpdate: false},
		"note":     {Type: "text", CreateOnly: true, Required: true},
		"body":     {Type: "partial"},
		"sec":      {Type: "section"},
		"readOnly": {Type: "text", ReadOnly: true, Readonly: true, Required: true},
	}}
	createErrs := ValidateFormCreate(form, map[string]any{})
	if len(createErrs["name"]) == 0 || len(createErrs["note"]) == 0 {
		t.Fatalf("create required: %+v", createErrs)
	}
	if len(createErrs["id"]) != 0 || len(createErrs["readOnly"]) != 0 {
		t.Fatalf("@update/readOnly create should skip: %+v", createErrs)
	}
	updateErrs := ValidateFormUpdate(form, map[string]any{})
	if len(updateErrs["name"]) == 0 {
		t.Fatalf("update required name: %+v", updateErrs)
	}
	if len(updateErrs["note"]) != 0 || len(updateErrs["readOnly"]) != 0 {
		t.Fatalf("@create/readOnly update should skip: %+v", updateErrs)
	}
}

func TestSafeColumnsSkipsReadOnlyRequiredAndOctoberSuffixes(t *testing.T) {
	res := &Resource{Resource: "x", Table: "x", Form: &FormSchema{Fields: map[string]FieldSchema{
		"name": {Type: "text", Required: true},
		"id":   {Type: "text", HiddenOnCreate: true},
		"ro":   {Type: "text", ReadOnly: true, Readonly: true},
	}}}
	safe := SafeColumns(res)
	if !safe["name"] || safe["ro"] || safe["name@update"] || safe["name@create"] {
		t.Fatalf("safe columns: %+v", safe)
	}
}

func TestSaveFormNormalizesOctoberSuffixes(t *testing.T) {
	repo := &fakeRepo{}
	hooks := NewHooks()
	res := &Resource{Resource: "x", Table: "x", Form: &FormSchema{Fields: map[string]FieldSchema{"name": {Type: "text"}}}}
	_, err := SaveForm(context.Background(), repo, hooks, res, map[string]any{"name@update": "x", "name": "y", "_tmp": "z"}, SaveUpdate, "1")
	if err != nil {
		t.Fatal(err)
	}
	if repo.updated["name"] != "y" || repo.updated["name@update"] != nil {
		t.Fatalf("suffix not normalized: %+v", repo.updated)
	}
}
