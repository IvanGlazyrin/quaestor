package laravelgo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const todosYAML = `
resource: todos
table: todos
label: Todos
icon: cpu
permissions:
  view: todos.todos.view
  manage: todos.todos.manage
list:
  defaultSort: { field: created_at, dir: desc }
  searchable: [serial, location]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: serial, label: Серийный номер, type: text, sortable: true }
    - { name: project.name, label: Project, type: relation }
    - { name: is_active, label: Активен, type: switch }
  filters:
    - { name: is_active, label: Только активные, type: checkbox }
    - { name: project_id, label: Project, type: relation, model: projects, labelField: name }
form:
  fields:
    serial: { label: Серийный номер, type: text, span: left, rules: "required|max:64" }
    project_id: { label: Project, type: relation, relation: project, labelField: name, span: right }
  tabs:
    Настройки:
      calibration:
        label: Калибровка
        type: repeater
        form:
          key: { type: text }
          value: { type: number }
  secondaryTabs:
    Статус:
      is_active: { label: Активен, type: switch, default: true }
`

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSchemaLoaderLoadsAndValidates(t *testing.T) {
	dir := writeTemp(t, "todos.yaml", todosYAML)
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	res, ok := l.Get("todos")
	if !ok {
		t.Fatal("todos not loaded")
	}
	if res.Table != "todos" || res.Label != "Todos" {
		t.Fatalf("bad resource: %+v", res)
	}
	if res.Permissions.View != "todos.todos.view" {
		t.Fatalf("permissions: %+v", res.Permissions)
	}
	if res.List == nil || len(res.List.Columns) != 4 {
		t.Fatalf("list columns: %+v", res.List)
	}
	if res.Form == nil || res.Form.Fields["serial"].Rules != "required|max:64" {
		t.Fatalf("form: %+v", res.Form)
	}
	if res.Form.Tabs["Настройки"]["calibration"].Type != "repeater" {
		t.Fatalf("repeater: %+v", res.Form.Tabs)
	}
}

func TestSchemaLoaderRejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"missing label":      "resource: x\ntable: x\n",
		"missing table":      "resource: x\nlabel: X\n",
		"bad table name":     "resource: x\ntable: 'x; drop table y'\nlabel: X\n",
		"bad field span":     "resource: x\ntable: x\nlabel: X\nform:\n  fields:\n    a: { type: text, span: middle }\n",
		"missing field type": "resource: x\ntable: x\nlabel: X\nform:\n  fields:\n    a: { label: A }\n",
	}
	for name, yaml := range cases {
		dir := writeTemp(t, "x.yaml", yaml)
		l := NewSchemaLoader(dir, false)
		if err := l.Load(); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestSchemaLoaderAcceptsEmptyFilterGroup(t *testing.T) {
	// October defaults an unspecified filter type to "group"; a typeless
	// filter therefore normalizes to an empty group and must still load.
	yaml := "resource: x\ntable: x\nlabel: X\nlist:\n  filters:\n    - { name: bare }\n"
	dir := writeTemp(t, "x.yaml", yaml)
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatalf("empty filter group should load, got %v", err)
	}
}

func TestSchemaLoaderNavigationGroupOrder(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Group order comes from the smallest navigation.order in the group, not
	// from the alphabetical group label.
	write("alpha.yaml", "resource: alpha\ntable: alpha\nlabel: Alpha\nnavigation: { group: Zeta, order: 1 }\n")
	write("zeta.yaml", "resource: zeta\ntable: zeta\nlabel: Zeta\nnavigation: { group: Alpha, order: 2 }\n")
	write("plain.yaml", "resource: plain\ntable: plain\nlabel: Plain\n")
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, g := range l.Navigation("/admin", nil) {
		labels = append(labels, g.Label)
	}
	want := []string{"Zeta", "Alpha", "Основное"}
	if len(labels) != len(want) {
		t.Fatalf("groups = %v, want %v", labels, want)
	}
	for i := range want {
		if labels[i] != want[i] {
			t.Fatalf("groups = %v, want %v", labels, want)
		}
	}
}

func TestSchemaLoaderNavigation(t *testing.T) {
	dir := writeTemp(t, "todos.yaml", todosYAML)
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatal(err)
	}
	groups := l.Navigation("/admin", nil)
	if len(groups) == 0 {
		t.Fatal("no navigation groups")
	}
	// permission filter hides when checker returns false
	groups = l.Navigation("/admin", func(perm string) bool { return false })
	if len(groups) != 0 {
		t.Fatalf("expected hidden nav, got %+v", groups)
	}
}

func TestValidateRelationManagerMetadata(t *testing.T) {
	res := &Resource{Resource: "todos", Table: "todos", Label: "Todos",
		Form: &FormSchema{Fields: map[string]FieldSchema{
			"tags": {Type: "relation", RelationManager: &RelationManager{
				Kind: "belongsToMany", RelatedTable: "tags",
				PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id",
			}},
		}}}
	if err := ValidateResource(res); err != nil {
		t.Fatalf("valid relation: %v", err)
	}

	bad := res.Form.Fields["tags"]
	bad.RelationManager = &RelationManager{Kind: "belongsToMany", RelatedTable: "tags; DROP TABLE x",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id", PivotRelatedKey: "tag_id"}
	res.Form.Fields["tags"] = bad
	if err := ValidateResource(res); err == nil {
		t.Fatal("want error for invalid relatedTable")
	}

	bad = res.Form.Fields["tags"]
	bad.RelationManager = &RelationManager{Kind: "belongsToMany", RelatedTable: "tags",
		PivotTable: "todo_tag", PivotForeignKey: "todo_id"} // missing pivotRelatedKey
	res.Form.Fields["tags"] = bad
	if err := ValidateResource(res); err == nil {
		t.Fatal("want error for missing pivotRelatedKey")
	}
}

// morphTo keeps the polymorphic pair on the owner: without morphName there is
// no type column, so an attach would write an id without its type.
func TestValidateRelationManagerMorphToRequiresMorphName(t *testing.T) {
	m := &RelationManager{Kind: "morphTo", RelatedTable: "posts", ForeignKey: "subject_id"}
	if err := validateRelationManager(m); err == nil {
		t.Fatal("morphTo without morphName: want error")
	}
	m.MorphName = "subject"
	if err := validateRelationManager(m); err != nil {
		t.Fatalf("morphTo with morphName: %v", err)
	}
	// morphName is enough: the id column derives as <morphName>_id.
	if err := validateRelationManager(&RelationManager{Kind: "morphTo", RelatedTable: "posts", MorphName: "subject"}); err != nil {
		t.Fatalf("morphTo with derived id column: %v", err)
	}
}

func TestHotReloadDev(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.yaml")
	if err := os.WriteFile(path, []byte("resource: x\ntable: x\nlabel: X\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l := NewSchemaLoader(dir, true) // dev hot-reload
	if _, ok := l.Get("x"); !ok {
		t.Fatal("x not loaded")
	}
	// rewrite file; dev re-scans on access
	if err := os.WriteFile(path, []byte("resource: y\ntable: y\nlabel: Y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := l.Get("y"); !ok {
		t.Fatal("hot reload did not pick up new resource")
	}
}

func TestSchemaLoaderPreservesCollapsibleSection(t *testing.T) {
	dir := writeTemp(t, "settings.yaml", `
resource: settings
table: settings
label: Settings
form:
  fields:
    advanced: { label: Advanced, type: section, collapsible: true, collapsed: true }
    cache_ttl: { label: Cache TTL, type: number }
`)
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	res, ok := l.Get("settings")
	if !ok {
		t.Fatal("settings not loaded")
	}
	advanced := res.Form.Fields["advanced"]
	if !advanced.Collapsible || !advanced.Collapsed {
		t.Fatalf("collapsible section options dropped: %+v", advanced)
	}
	// The UI reads the flags from JSON, so the json tags must emit them too.
	raw, err := json.Marshal(advanced)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["collapsible"] != true || payload["collapsed"] != true {
		t.Fatalf("json payload = %s", raw)
	}
}
