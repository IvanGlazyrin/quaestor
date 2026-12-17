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
list:
  scopes:
    active:
      type: switch
      label: Active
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
	// October `list.scopes` is an alias for `list.filters`.
	if res.List == nil || len(res.List.Filters) != 1 || res.List.Filters[0].Name != "active" || res.List.Filters[0].Type != "switch" {
		t.Fatalf("list.scopes alias: %+v", res.List)
	}
}

// TestOctoberNormalizationFixture compares the complete canonical projection
// (every field, every projected key, every fixture section) against the shared
// expected document - not a subset. The projection is the adapter surface; a
// field or key that one language cannot produce fails the test.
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
	var expected map[string]any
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

	actual := map[string]any{
		"form":           map[string]any{"fields": projectGoFields(res.Form.Fields)},
		"list":           map[string]any{"filters": projectGoFilters(res.List.Filters)},
		"customMessages": projectGoMessages(res.CustomMessages),
	}
	// Round-trip through JSON so ints/typed slices compare like the decoded
	// expected document (int 5 -> float64 5, []any stays []any).
	actualDoc := jsonRoundTrip(t, actual)
	if !reflect.DeepEqual(actualDoc, expected) {
		got, _ := json.MarshalIndent(actualDoc, "", "  ")
		want, _ := json.MarshalIndent(expected, "", "  ")
		t.Fatalf("fixture mismatch\n got: %s\nwant: %s", got, want)
	}
}

func jsonRoundTrip(t *testing.T, value any) any {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal projection: %v", err)
	}
	var out any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal projection: %v", err)
	}
	return out
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullZeroInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

// projectGoField mirrors the TS/PHP projections: the full FieldSchema surface
// both adapters can emit. Keys the Go struct cannot represent (contract-only,
// e.g. comment) project as null.
func projectGoField(field FieldSchema) map[string]any {
	return map[string]any{
		"type":            field.Type,
		"span":            nullString(field.Span),
		"readOnly":        field.ReadOnly,
		"readonly":        field.Readonly,
		"required":        field.Required,
		"disabled":        field.Disabled,
		"rules":           nullString(field.Rules),
		"options":         projectGoOptions(field.Options),
		"mode":            nullString(field.Mode),
		"format":          nullString(field.Format),
		"placeholder":     nullString(field.Placeholder),
		"hint":            nullString(field.Hint),
		"path":            nullString(field.Path),
		"labelField":      nullString(field.LabelField),
		"nameFrom":        nullString(field.NameFrom),
		"tab":             nullString(field.Tab),
		"tabSuffix":       field.TabSuffix,
		"vendor":          field.Vendor,
		"customSuffix":    nullString(field.CustomSuffix),
		"hiddenOnCreate":  field.HiddenOnCreate,
		"hiddenOnUpdate":  field.HiddenOnUpdate,
		"createOnly":      field.CreateOnly,
		"updateOnly":      field.UpdateOnly,
		"label":           nullString(field.Label),
		"default":         field.Default,
		"hidden":          field.Hidden,
		"cssClass":        nullString(field.CssClass),
		"comment":         nil,
		"commentAbove":    nullString(field.CommentAbove),
		"collapsible":     field.Collapsible,
		"collapsed":       field.Collapsed,
		"dependsOn":       field.DependsOn,
		"trigger":         field.Trigger,
		"optionsSource":   nullString(field.OptionsSource),
		"relation":        nullString(field.Relation),
		"model":           nullString(field.Model),
		"valueField":      nullString(field.ValueField),
		"multiple":        field.Multiple,
		"form":            projectGoFields(field.Form),
		"minItems":        nullZeroInt(field.MinItems),
		"maxItems":        nullZeroInt(field.MaxItems),
		"min":             field.Min,
		"max":             field.Max,
		"step":            field.Step,
		"accept":          nullString(field.Accept),
		"maxSize":         nullZeroInt(field.MaxSize),
		"disk":            nullString(field.Disk),
		"uploadUrl":       nullString(field.UploadURL),
		"widget":          nullString(field.Widget),
		"props":           field.Props,
		"prompt":          nullString(field.Prompt),
		"emptyOption":     nullString(field.EmptyOption),
		"orderBy":         nullString(field.OrderBy),
		"scope":           nullString(field.Scope),
		"size":            field.Size,
		"language":        nullString(field.Language),
		"html":            nullString(field.Html),
		"attributes":      field.Attributes,
		"modelClass":      nullString(field.ModelClass),
		"relationManager": field.RelationManager,
	}
}

func projectGoFields(fields map[string]FieldSchema) any {
	if len(fields) == 0 {
		return nil
	}
	out := make(map[string]any, len(fields))
	for name, field := range fields {
		out[name] = projectGoField(field)
	}
	return out
}

func projectGoOptions(options []Option) any {
	if len(options) == 0 {
		return nil
	}
	out := make([]any, 0, len(options))
	for _, option := range options {
		out = append(out, map[string]any{"value": option.Value, "label": option.Label})
	}
	return out
}

func projectGoFilter(filter Filter) map[string]any {
	return map[string]any{
		"name":       nullString(filter.Name),
		"type":       nullString(filter.Type),
		"label":      nullString(filter.Label),
		"default":    filter.Default,
		"options":    projectGoOptions(filter.Options),
		"scope":      nullString(filter.Scope),
		"labelField": nullString(filter.LabelField),
		"nameFrom":   nullString(filter.NameFrom),
		"filters":    projectGoFilters(filter.Filters),
	}
}

func projectGoFilters(filters []Filter) any {
	if len(filters) == 0 {
		return nil
	}
	out := make([]any, 0, len(filters))
	for _, filter := range filters {
		out = append(out, projectGoFilter(filter))
	}
	return out
}

func projectGoMessages(messages *CustomMessages) map[string]any {
	if messages == nil {
		messages = &CustomMessages{}
	}
	return map[string]any{
		"notFound":    messages.NotFound,
		"flashSave":   messages.FlashSave,
		"flashCreate": messages.FlashCreate,
		"flashUpdate": messages.FlashUpdate,
		"flashDelete": messages.FlashDelete,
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
