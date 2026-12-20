package laravelgo

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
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
	if len(name.Options) != 2 || name.Options[0].Value != "open" || name.Options[1].Label != "Done" {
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

// TestOptionsPreserveAuthorOrder pins that an options map keeps the order the
// author wrote (October semantics, matching TS Object.entries and PHP arrays)
// instead of sorted Go map keys, in every option position: form fields, tabs,
// secondaryTabs, form pages, filters, columns, relation pivot fields, wrapped
// repeater forms and the `scopes` alias. Anchors/aliases used as options values
// are followed, and arbitrary pass-through maps are not rewritten.
func TestOptionsPreserveAuthorOrder(t *testing.T) {
	dir := t.TempDir()
	fixture := `
resource: ordered
table: ordered
label: Ordered
shared_options: &shared
  zeta: Z
  alpha: A
form:
  fields:
    status:
      type: dropdown
      options:
        zeta: Z
        alpha: A
        middle: M
    anchored:
      type: dropdown
      options: &local
        omega: O
        beta: B
    anchored_again:
      type: dropdown
      options: *local
    aliased:
      type: dropdown
      options: *shared
    rich:
      type: dropdown
      options:
        second: { label: Two }
        first: First
    null_value:
      type: dropdown
      options:
        a: { label: A, value: null }
    decoded_keys:
      type: dropdown
      options:
        01: Leading
        true: Bool
        1.0: Float
        0x10: Hex
    merged:
      <<: &merged_base
        type: dropdown
        options: { gamma: G, delta: D }
    items:
      type: repeater
      form:
        fields:
          nested:
            type: dropdown
            options: { zeta: Z, alpha: A }
          deeper:
            type: repeater
            form:
              fields:
                leaf:
                  type: dropdown
                  options: { second: S, first: F }
    tags:
      type: relation
      relationManager:
        kind: belongsToMany
        relatedTable: tags
        pivotTable: article_tag
        pivotForeignKey: article_id
        pivotRelatedKey: tag_id
        pivotFields:
          - name: amount
            type: number
            options: { zeta: Z, alpha: A }
    widget:
      type: text
      props:
        options:
          keep: mapping
  tabs:
    Meta:
      tabbed:
        type: dropdown
        options: { live: Live, draft: Draft }
  secondaryTabs:
    Sidebar:
      aside:
        type: dropdown
        options: { second: S, first: F }
create:
  form:
    fields:
      page:
        type: dropdown
        options: { second: S, first: F }
list:
  columns:
    - name: title
      options: { b: B, a: A }
  filters:
    status:
      type: switch
      options: { omega: O, beta: B }
`
	// `scopes` is normalized into `filters`; its options keep the order too.
	scoped := `
resource: scoped
table: scoped
label: Scoped
list:
  scopes:
    status:
      type: switch
      options: { omega: O, beta: B }
`
	for name, data := range map[string]string{"ordered.yaml": fixture, "scoped.yaml": scoped} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatalf("load ordered options: %v", err)
	}
	res, ok := loader.Get("ordered")
	if !ok {
		t.Fatal("ordered not loaded")
	}
	fields := res.Form.Fields
	assertOptionValues(t, fields["status"].Options, "zeta", "alpha", "middle")
	if fields["status"].Options[0].Label != "Z" {
		t.Fatalf("option label: %+v", fields["status"].Options[0])
	}
	assertOptionValues(t, fields["anchored"].Options, "omega", "beta")
	assertOptionValues(t, fields["anchored_again"].Options, "omega", "beta")
	assertOptionValues(t, fields["aliased"].Options, "zeta", "alpha")
	assertOptionValues(t, fields["rich"].Options, "second", "first")
	if fields["rich"].Options[0].Label != "Two" {
		t.Fatalf("mapping option label: %+v", fields["rich"].Options[0])
	}
	// A null mapping-label value falls back to the option key, like TS/PHP.
	assertOptionValues(t, fields["null_value"].Options, "a")
	if fields["null_value"].Options[0].Label != "A" {
		t.Fatalf("null option value: %+v", fields["null_value"].Options[0])
	}
	// Option keys are decoded ("01"/true/1.0 are the number 1, 0x10 is 16),
	// then stringified like the map[any]any path.
	assertOptionValues(t, fields["decoded_keys"].Options, "1", "1", "1", "16")
	assertOptionValues(t, fields["merged"].Options, "gamma", "delta")
	// October wraps repeater subforms in `fields:`; nested wrappers recurse.
	assertOptionValues(t, fields["items"].Form["nested"].Options, "zeta", "alpha")
	assertOptionValues(t, fields["items"].Form["deeper"].Form["leaf"].Options, "second", "first")
	assertOptionValues(t, fields["tags"].RelationManager.PivotFields[0].Options, "zeta", "alpha")
	if props, ok := fields["widget"].Props["options"].(map[string]any); !ok || props["keep"] != "mapping" {
		t.Fatalf("props.options must stay a mapping: %+v", fields["widget"].Props)
	}
	assertOptionValues(t, res.Form.Tabs["Meta"]["tabbed"].Options, "live", "draft")
	assertOptionValues(t, res.Form.SecondaryTabs["Sidebar"]["aside"].Options, "second", "first")
	assertOptionValues(t, res.Create.Form.Fields["page"].Options, "second", "first")
	assertOptionValues(t, res.List.Columns[0].Options, "b", "a")
	assertOptionValues(t, res.List.Filters[0].Options, "omega", "beta")

	scopedRes, ok := loader.Get("scoped")
	if !ok {
		t.Fatal("scoped not loaded")
	}
	assertOptionValues(t, scopedRes.List.Filters[0].Options, "omega", "beta")
}

// TestOptionsMergeExpansion pins that a YAML merge key inside an options map is
// expanded with yaml.v3 precedence (explicit keys win, the earlier mapping of a
// merge sequence wins) instead of becoming a bogus `<<` option, and that the
// merged anchor is cloned: a pass-through use of the same anchor keeps its
// mapping shape.
func TestOptionsMergeExpansion(t *testing.T) {
	dir := t.TempDir()
	fixture := `
resource: merged
table: merged
label: Merged
common_options: &common
  zeta: Z
  alpha: A
other_options: &other
  alpha: Other
  beta: B
shared_field: &shared_field
  type: dropdown
  options: { zeta: Z, alpha: A }
form:
  fields:
    direct:
      type: dropdown
      options:
        <<: *common
        middle: M
    overridden:
      type: dropdown
      options:
        <<: *common
        alpha: Override
    sequenced:
      type: dropdown
      options:
        <<: [*common, *other]
        beta: Sequence
    merged_field:
      <<: *shared_field
    passthrough:
      type: text
      props:
        field: *shared_field
`
	if err := os.WriteFile(filepath.Join(dir, "merged.yaml"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatalf("load merged options: %v", err)
	}
	res, ok := loader.Get("merged")
	if !ok {
		t.Fatal("merged not loaded")
	}
	fields := res.Form.Fields
	// Explicit entries keep their document order, inherited ones follow in
	// merge order.
	assertOptionValues(t, fields["direct"].Options, "middle", "zeta", "alpha")
	assertOptionValues(t, fields["overridden"].Options, "alpha", "zeta")
	if fields["overridden"].Options[0].Label != "Override" {
		t.Fatalf("explicit option must win the merge: %+v", fields["overridden"].Options[0])
	}
	assertOptionValues(t, fields["sequenced"].Options, "beta", "zeta", "alpha")
	if fields["sequenced"].Options[0].Label != "Sequence" {
		t.Fatalf("explicit option must win the merge sequence: %+v", fields["sequenced"].Options[0])
	}
	assertOptionValues(t, fields["merged_field"].Options, "zeta", "alpha")
	if props, ok := fields["passthrough"].Props["field"].(map[string]any); !ok {
		t.Fatalf("pass-through field must stay a mapping: %+v", fields["passthrough"].Props)
	} else if options, ok := props["options"].(map[string]any); !ok || options["zeta"] != "Z" {
		t.Fatalf("merge must not rewrite the shared anchor: %+v", props["options"])
	}
}

// TestOptionsRecursiveMergeFailsCleanly pins that a self-referential merge in
// options is reported by the YAML decoder as a clean load error instead of a
// stack overflow inside the order rewrite.
func TestOptionsRecursiveMergeFailsCleanly(t *testing.T) {
	dir := t.TempDir()
	fixture := `
resource: recursive
table: recursive
label: Recursive
form:
  fields:
    loop:
      type: dropdown
      options: &o
        <<: *o
`
	if err := os.WriteFile(filepath.Join(dir, "recursive.yaml"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	err := NewSchemaLoader(dir, false).Load()
	if err == nil {
		t.Fatal("a recursive merge must fail to load")
	}
	if !strings.Contains(err.Error(), "contains itself") {
		t.Fatalf("want the yaml anchor error, got: %v", err)
	}
}

// TestOptionsDuplicateKeyFailsLoad pins that a duplicate key in an options map
// stays a parse error (yaml.v3 rejects duplicate mapping keys) instead of
// silently becoming two options.
func TestOptionsDuplicateKeyFailsLoad(t *testing.T) {
	dir := t.TempDir()
	fixture := `
resource: duplicate
table: duplicate
label: Duplicate
form:
  fields:
    status:
      type: dropdown
      options:
        a: First
        a: Second
`
	if err := os.WriteFile(filepath.Join(dir, "duplicate.yaml"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	err := NewSchemaLoader(dir, false).Load()
	if err == nil {
		t.Fatal("duplicate option keys must fail to load")
	}
	if !strings.Contains(err.Error(), "already defined") {
		t.Fatalf("want the yaml duplicate key error, got: %v", err)
	}
}

func assertOptionValues(t *testing.T, options []Option, want ...string) {
	t.Helper()
	got := make([]string, 0, len(options))
	for _, option := range options {
		got = append(got, toString(option.Value))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("options order = %v, want %v", got, want)
	}
}

// TestNormalizeRawResourcePages pins that create/update/preview forms go
// through the same alias normalization as the top-level form and that page
// customMessages inherit flashSave.
func TestNormalizeRawResourcePages(t *testing.T) {
	raw := map[string]any{
		"create": map[string]any{
			"form": map[string]any{
				"tabs": map[string]any{
					"Content": map[string]any{
						"summary@update": map[string]any{
							"type":    "dropdown",
							"options": map[string]any{"live": "Live", "draft": "Draft"},
						},
					},
				},
			},
		},
		"update": map[string]any{
			"customMessages": map[string]any{"flashSave": "Saved"},
		},
	}

	normalized := NormalizeRawResource(raw)

	create := asMap(normalized["create"])
	content := asMap(asMap(create["form"])["tabs"])
	tab := asMap(content["Content"])
	rawField, ok := tab["summary"]
	if !ok || tab["summary@update"] != nil {
		t.Fatalf("page tab field not normalized: %+v", tab)
	}
	field := asMap(rawField)
	if field["type"] != "select" || field["updateOnly"] != true || field["hiddenOnCreate"] != true {
		t.Fatalf("page field aliases: %+v", field)
	}
	options, _ := field["options"].([]any)
	if len(options) != 2 || asMap(options[0])["value"] != "draft" {
		t.Fatalf("page options map: %+v", field["options"])
	}

	messages := asMap(asMap(normalized["update"])["customMessages"])
	if messages["flashCreate"] != "Saved" || messages["flashUpdate"] != "Saved" {
		t.Fatalf("page customMessages fallback: %+v", messages)
	}
}

// TestOctoberNormalizationFixture compares the complete canonical projection
// (the whole normalized document restricted to the keys the Go adapter can
// emit: top level, list, form fields/tabs/secondaryTabs, columns, filters and
// form pages) against the shared expected document - not a subset. The
// projection is the adapter surface; a key that one language cannot produce
// fails the test.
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

	actual := projectGoResource(res)
	// Round-trip through JSON so ints/typed slices compare like the decoded
	// expected document (int 5 -> float64 5, []any stays []any).
	actualDoc := jsonRoundTrip(t, actual)
	if !reflect.DeepEqual(actualDoc, expected) {
		got, _ := json.MarshalIndent(actualDoc, "", "  ")
		want, _ := json.MarshalIndent(expected, "", "  ")
		t.Fatalf("fixture mismatch\n got: %s\nwant: %s", got, want)
	}
}

// projectGoResource is the canonical document projection shared with the TS
// and PHP fixture tests: every Resource key the Go reference adapter can emit.
func projectGoResource(res *Resource) map[string]any {
	return map[string]any{
		"resource":            nullString(res.Resource),
		"table":               nullString(res.Table),
		"label":               nullString(res.Label),
		"icon":                nullString(res.Icon),
		"name":                nullString(res.Name),
		"modelClass":          nullString(res.ModelClass),
		"defaultRedirect":     nullString(res.DefaultRedirect),
		"requiredPermissions": nilIfEmptyStrings(res.RequiredPermissions),
		"permissions":         projectGoPermissions(res.Permissions),
		"navigation":          projectGoNavigation(res.Navigation),
		"design":              projectGoDesign(res.Design),
		"create":              projectGoFormPage(res.Create),
		"update":              projectGoFormPage(res.Update),
		"preview":             projectGoFormPage(res.Preview),
		"customMessages":      projectGoMessages(res.CustomMessages),
		"list":                projectGoList(res.List),
		"form":                projectGoForm(res.Form),
	}
}

func projectGoPermissions(p Permissions) map[string]any {
	return map[string]any{
		"view":        nullString(p.View),
		"manage":      nullString(p.Manage),
		"modelView":   nullString(p.ModelView),
		"modelCreate": nullString(p.ModelCreate),
		"modelUpdate": nullString(p.ModelUpdate),
		"modelDelete": nullString(p.ModelDelete),
	}
}

func projectGoNavigation(n *Navigation) map[string]any {
	out := map[string]any{"group": nil, "order": nil, "hidden": false, "url": nil}
	if n == nil {
		return out
	}
	out["group"] = nullString(n.Group)
	out["order"] = nullZeroInt(n.Order)
	out["hidden"] = n.Hidden
	out["url"] = nullString(n.URL)
	return out
}

func projectGoDesign(d *FormDesign) map[string]any {
	out := map[string]any{
		"displayMode":    nil,
		"horizontalMode": false,
		"surveyMode":     false,
		"size":           nil,
		"sidebarSize":    nil,
		"secondaryLabel": nil,
		"changeMonitor":  false,
	}
	if d == nil {
		return out
	}
	out["displayMode"] = nullString(d.DisplayMode)
	out["horizontalMode"] = d.HorizontalMode
	out["surveyMode"] = d.SurveyMode
	out["size"] = d.Size
	out["sidebarSize"] = nullZeroInt(d.SidebarSize)
	out["secondaryLabel"] = nullString(d.SecondaryLabel)
	out["changeMonitor"] = d.ChangeMonitor
	return out
}

// projectGoFormPage mirrors the TS/PHP page projection: every FormPage key the
// Go struct represents. Page-level flashSave/flashDelete/notFound/close/
// refresh/context are contract-only (no Go field) and stay excluded.
func projectGoFormPage(page *FormPage) any {
	if page == nil {
		return nil
	}
	return map[string]any{
		"title":          nullString(page.Title),
		"redirect":       nullString(page.Redirect),
		"redirectClose":  nullString(page.RedirectClose),
		"form":           projectGoForm(page.Form),
		"customMessages": projectGoMessages(page.CustomMessages),
		"design":         projectGoDesign(page.Design),
	}
}

func projectGoForm(form *FormSchema) any {
	if form == nil {
		return nil
	}
	return map[string]any{
		"fields":        projectGoFields(form.Fields),
		"tabs":          projectGoTabMap(form.Tabs),
		"secondaryTabs": projectGoTabMap(form.SecondaryTabs),
	}
}

func projectGoTabMap(tabs map[string]map[string]FieldSchema) any {
	if len(tabs) == 0 {
		return nil
	}
	out := make(map[string]any, len(tabs))
	for tab, fields := range tabs {
		out[tab] = projectGoFields(fields)
	}
	return out
}

func projectGoList(list *ListSchema) any {
	if list == nil {
		return nil
	}
	return map[string]any{
		"defaultSort":      projectGoSort(list.DefaultSort),
		"perPage":          nullZeroInt(list.PerPage),
		"recordsPerPage":   nullZeroInt(list.RecordsPerPage),
		"perPageOptions":   nilIfEmptyInts(list.PerPageOptions),
		"searchable":       nilIfEmptyStrings(list.Searchable),
		"columns":          projectGoColumns(list.Columns),
		"filters":          projectGoFilters(list.Filters),
		"bulkActions":      nilIfEmptyStrings(list.BulkActions),
		"noRecordsMessage": nullString(list.NoRecordsMessage),
		"recordUrl":        nullString(list.RecordURL),
		"recordOnClick":    nullString(list.RecordOnClick),
		"showCheckboxes":   optionalBool(list.ShowCheckboxes),
		"showSorting":      optionalBool(list.ShowSorting),
		"showSetup":        optionalBool(list.ShowSetup),
		"showPageNumbers":  optionalBool(list.ShowPageNumbers),
		"importable":       list.Importable,
		"exportable":       list.Exportable,
		"toolbar":          list.Toolbar,
		"filter":           list.Filter,
		"modelClass":       nullString(list.ModelClass),
		"name":             nullString(list.Name),
		"title":            nullString(list.Title),
		"context":          nullString(list.Context),
	}
}

func projectGoSort(sort *Sort) any {
	if sort == nil {
		return nil
	}
	return map[string]any{
		"field":     nullString(sort.Field),
		"dir":       nullString(sort.Dir),
		"column":    nullString(sort.Column),
		"direction": nullString(sort.Direction),
	}
}

func projectGoColumns(columns []Column) any {
	if len(columns) == 0 {
		return nil
	}
	out := make([]any, 0, len(columns))
	for _, column := range columns {
		out = append(out, projectGoColumn(column))
	}
	return out
}

// projectGoColumn mirrors the TS/PHP column projection: the full Go Column
// struct surface.
func projectGoColumn(column Column) map[string]any {
	return map[string]any{
		"name":       nullString(column.Name),
		"label":      nullString(column.Label),
		"type":       nullString(column.Type),
		"sortable":   column.Sortable,
		"searchable": column.Searchable,
		"renderer":   nullString(column.Renderer),
		"relation":   nullString(column.Relation),
		"invisible":  column.Invisible,
		"cssClass":   nullString(column.CssClass),
		"width":      nullString(column.Width),
		"format":     nullString(column.Format),
		"valueFrom":  nullString(column.ValueFrom),
		"select":     nullString(column.Select),
		"clickable":  column.Clickable,
		"conditions": column.Conditions,
		"scope":      nullString(column.Scope),
		"orderBy":    nullString(column.OrderBy),
		"order":      nullString(column.Order),
		"nameFrom":   nullString(column.NameFrom),
		"path":       nullString(column.Path),
		"currency":   nullString(column.Currency),
		"options":    projectGoOptions(column.Options),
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

func optionalBool(b *bool) any {
	if b == nil {
		return nil
	}
	return *b
}

func nilIfEmptyStrings(values []string) any {
	if len(values) == 0 {
		return nil
	}
	return values
}

func nilIfEmptyInts(values []int) any {
	if len(values) == 0 {
		return nil
	}
	return values
}

// projectGoField mirrors the TS/PHP projections: the full FieldSchema surface
// the Go struct can represent. Contract-only keys (listed in
// contractOnlyFieldKeys) have no Go field and stay out of the projection.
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

// projectGoFilter mirrors the TS/PHP filter projection: the full Go Filter
// struct surface.
func projectGoFilter(filter Filter) map[string]any {
	return map[string]any{
		"name":        nullString(filter.Name),
		"label":       nullString(filter.Label),
		"type":        nullString(filter.Type),
		"model":       nullString(filter.Model),
		"modelClass":  nullString(filter.ModelClass),
		"labelField":  nullString(filter.LabelField),
		"valueField":  nullString(filter.ValueField),
		"nameFrom":    nullString(filter.NameFrom),
		"options":     projectGoOptions(filter.Options),
		"emptyOption": nullString(filter.EmptyOption),
		"scope":       nullString(filter.Scope),
		"default":     filter.Default,
		"conditions":  filter.Conditions,
		"orderBy":     nullString(filter.OrderBy),
		"order":       nullString(filter.Order),
		"filters":     projectGoFilters(filter.Filters),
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
		"notFound":    nullString(messages.NotFound),
		"flashSave":   nullString(messages.FlashSave),
		"flashCreate": nullString(messages.FlashCreate),
		"flashUpdate": nullString(messages.FlashUpdate),
		"flashDelete": nullString(messages.FlashDelete),
	}
}

// contractOnlyFieldKeys are FieldSchema keys that exist in the contract but
// have no Go struct field (adapters/laravel-go/schema.go), so the Go reference
// adapter cannot emit them and the shared fixture cannot compare them. The
// contract-sync test fails if the list drifts from spec/inertia-contract.ts.
var contractOnlyFieldKeys = []string{
	"comment", // Go only represents commentAbove
	"relationSearchUrl",
	"sortableItems",
	"conditions",
	"valueFrom",
	"select",
	"clickable",
	"nested",
	"useTabs",
	"style",
	"placement",
	"groups",
	"deferredBinding",
	"pivot",
}

// contractOnlyFormPageKeys are FormPageConfig keys without a Go FormPage field.
var contractOnlyFormPageKeys = []string{
	"flashSave", // page-level flash fields live only in customMessages
	"flashDelete",
	"notFound",
	"close",
	"refresh",
	"context",
}

func TestContractOnlyExclusionsMatchContract(t *testing.T) {
	assertProjectionCoversContract(t, "FieldSchema", reflect.TypeOf(FieldSchema{}), mapKeys(projectGoField(FieldSchema{})), contractOnlyFieldKeys)
	assertProjectionCoversContract(t, "FormPageConfig", reflect.TypeOf(FormPage{}), mapKeys(projectGoFormPage(&FormPage{}).(map[string]any)), contractOnlyFormPageKeys)
}

// contractMembers returns the explicit members of an interface in the shared
// contract (index signatures are skipped).
func contractMembers(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "spec", "inertia-contract.ts"))
	if err != nil {
		t.Fatalf("read contract: %v", err)
	}
	src := string(data)
	start := strings.Index(src, "export interface "+name+" {")
	if start < 0 {
		t.Fatalf("contract interface %s not found", name)
	}
	end := strings.Index(src[start:], "\n}")
	if end < 0 {
		t.Fatalf("contract interface %s is not closed", name)
	}
	memberRe := regexp.MustCompile(`(?m)^ {2}([A-Za-z_$][A-Za-z0-9_$]*)\??:`)
	var out []string
	for _, match := range memberRe.FindAllStringSubmatch(src[start:start+end], -1) {
		out = append(out, match[1])
	}
	return out
}

func mapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	return out
}

// assertProjectionCoversContract keeps the exclusion lists honest: every
// contract member is either projected or explicitly excluded, no excluded key
// is stale (gone from the contract) or also projected, and every projected key
// is an explicit contract member (the index signature is not an escape hatch).
// An excluded key must also be absent from the Go struct's json/yaml tags: if
// the adapter grows a field for it, the exclusion would silently keep it out
// of the comparison forever.
func assertProjectionCoversContract(t *testing.T, name string, structType reflect.Type, projected, excluded []string) {
	t.Helper()
	members := contractMembers(t, name)
	memberSet := map[string]bool{}
	for _, member := range members {
		memberSet[member] = true
	}
	projectedSet := map[string]bool{}
	for _, key := range projected {
		projectedSet[key] = true
		if !memberSet[key] {
			t.Errorf("%s: projected key %q is not a contract member", name, key)
		}
	}
	tagNames := structTagNames(structType)
	handled := map[string]bool{}
	for _, key := range projected {
		handled[key] = true
	}
	for _, key := range excluded {
		if !memberSet[key] {
			t.Errorf("%s: excluded key %q is not a contract member (stale exclusion)", name, key)
		}
		if projectedSet[key] {
			t.Errorf("%s: key %q is both projected and excluded", name, key)
		}
		if tagNames[key] {
			t.Errorf("%s: excluded key %q is a Go struct field now - project it and drop the exclusion", name, key)
		}
		handled[key] = true
	}
	for _, member := range members {
		if !handled[member] {
			t.Errorf("%s: contract member %q is neither projected nor excluded", name, member)
		}
	}
}

// structTagNames collects the json/yaml tag names declared on a struct's
// fields (embedded structs included), the same names a Go decoder accepts.
// Embedded fields contribute both their own tag and the tags of their fields;
// embedded pointers are dereferenced instead of panicking.
func structTagNames(typ reflect.Type) map[string]bool {
	names := map[string]bool{}
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct {
		return names
	}
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		for _, tagKey := range []string{"json", "yaml"} {
			tag := field.Tag.Get(tagKey)
			if tag == "" || tag == "-" {
				continue
			}
			if name := strings.Split(tag, ",")[0]; name != "" {
				names[name] = true
			}
		}
		if field.Anonymous {
			for name := range structTagNames(field.Type) {
				names[name] = true
			}
		}
	}
	return names
}

func TestStructTagNamesEmbedded(t *testing.T) {
	type inner struct {
		Pivot int `json:"pivot"`
	}
	type tagged struct {
		inner `json:"flat"`
	}
	type pointer struct {
		*inner
	}
	names := structTagNames(reflect.TypeOf(tagged{}))
	for _, want := range []string{"pivot", "flat"} {
		if !names[want] {
			t.Fatalf("missing tag %q in %v", want, names)
		}
	}
	if got := structTagNames(reflect.TypeOf(pointer{})); !got["pivot"] {
		t.Fatalf("embedded pointer lost its fields: %v", got)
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

func TestOptionsAliasTargetIsCloned(t *testing.T) {
	dir := t.TempDir()
	writeDXResource(t, dir, "shared.yaml", `
resource: shared
table: shared
label: Shared
form:
  fields:
    status: &shared_field
      type: dropdown
      options: { zeta: Z, alpha: A }
    widget:
      type: text
      props: *shared_field
`)
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	res, ok := l.Get("shared")
	if !ok {
		t.Fatal("resource not loaded")
	}
	fields := res.Form.Fields
	if got := fields["status"].Options; len(got) != 2 || got[0].Value != "zeta" || got[1].Value != "alpha" {
		t.Fatalf("options order lost: %+v", got)
	}
	props, ok := fields["widget"].Props["options"].(map[string]any)
	if !ok {
		t.Fatalf("shared anchor rewritten through a plain alias: %#v", fields["widget"].Props)
	}
	if len(props) != 2 {
		t.Fatalf("unexpected props.options: %#v", props)
	}
}
