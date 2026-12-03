package laravelgo

import (
	"os"
	"path/filepath"
	"testing"
)

const sensorsYAML = `
resource: sensors
table: sensors
label: Датчики
icon: cpu
permissions:
  view: telemetry.sensors.view
  manage: telemetry.sensors.manage
list:
  defaultSort: { field: created_at, dir: desc }
  searchable: [serial, location]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: serial, label: Серийный номер, type: text, sortable: true }
    - { name: farm.name, label: Ферма, type: relation }
    - { name: is_active, label: Активен, type: switch }
  filters:
    - { name: is_active, label: Только активные, type: checkbox }
    - { name: farm_id, label: Ферма, type: relation, model: farms, labelField: name }
form:
  fields:
    serial: { label: Серийный номер, type: text, span: left, rules: "required|max:64" }
    farm_id: { label: Ферма, type: relation, relation: farm, labelField: name, span: right }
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
	dir := writeTemp(t, "sensors.yaml", sensorsYAML)
	l := NewSchemaLoader(dir, false)
	if err := l.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}
	res, ok := l.Get("sensors")
	if !ok {
		t.Fatal("sensors not loaded")
	}
	if res.Table != "sensors" || res.Label != "Датчики" {
		t.Fatalf("bad resource: %+v", res)
	}
	if res.Permissions.View != "telemetry.sensors.view" {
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
		"missing label":     "resource: x\ntable: x\n",
		"missing table":     "resource: x\nlabel: X\n",
		"bad table name":    "resource: x\ntable: 'x; drop table y'\nlabel: X\n",
		"bad field span":    "resource: x\ntable: x\nlabel: X\nform:\n  fields:\n    a: { type: text, span: middle }\n",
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

func TestSchemaLoaderNavigation(t *testing.T) {
	dir := writeTemp(t, "sensors.yaml", sensorsYAML)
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
