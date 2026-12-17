package laravelgo

import (
	"strings"
	"testing"
)

// contractOnlyYAML sets every still-inert key tracked by contractOnlyFields,
// including fields nested in tabs and repeater forms.
const contractOnlyYAML = `
resource: todos
table: todos
label: Todos
design: { displayMode: sidebar }
customMessages: { flashSave: Saved }
create:
  title: Create todo
  flashSave: Saved
  design: { size: large }
list:
  showSetup: true
  showPageNumbers: true
  toolbar: [export]
  filter: { is_active: 1 }
  bulkActions: [delete, export]
form:
  fields:
    title: { type: text, sortableItems: false, comment: "shown next to the label" }
  tabs:
    Meta:
      nested:
        type: repeater
        form:
          child: { type: text, comment: "nested comment" }
`

func TestContractOnlyKeysWarnOnceInDevOnly(t *testing.T) {
	wantKeys := []string{
		"design",
		"create.title",
		"create.flashSave",
		"create.design",
		"list.showSetup",
		"list.showPageNumbers",
		"list.toolbar",
		"list.filter",
		"list.bulkActions",
		"form.fields.title.sortableItems",
		"form.fields.title.comment",
		"form.tabs.Meta.nested.form.child.comment",
	}
	for _, dev := range []bool{true, false} {
		name := "prod"
		if dev {
			name = "dev"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeDXResource(t, dir, "todos.yaml", contractOnlyYAML)
			logger, buf := captureLogger()
			loader := NewSchemaLoader(dir, dev)
			loader.Logger = logger
			if err := loader.Load(); err != nil {
				t.Fatal(err)
			}
			out := buf.String()
			if !dev {
				if out != "" {
					t.Fatalf("production logged: %s", out)
				}
				return
			}
			for _, key := range wantKeys {
				if !strings.Contains(out, "key="+key) {
					t.Fatalf("missing contract-only warning for %q in: %s", key, out)
				}
			}
			// customMessages.flashSave is honored as a fallback for
			// flashCreate/flashUpdate, so it must not be reported as inert.
			// (Page-level create.flashSave is inert and still warns.)
			if strings.Contains(out, "key=customMessages.flashSave") {
				t.Fatalf("customMessages.flashSave warned although it is honored: %s", out)
			}
			// Contract-only keys must not also be reported as unknown.
			if strings.Contains(out, "unknown resource schema key") {
				t.Fatalf("contract-only keys reported as unknown: %s", out)
			}
			// A hot reload re-reads the same file: warn once, not per load.
			buf.Reset()
			if err := loader.Load(); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(buf.String(), "resource schema key has no effect") {
				t.Fatalf("contract-only keys warned again on reload: %s", buf.String())
			}
		})
	}
}

func TestContractOnlyKeysDoNotWarnForImplementedKeys(t *testing.T) {
	dir := t.TempDir()
	writeDXResource(t, dir, "todos.yaml", `
resource: todos
table: todos
label: Todos
create:
  redirect: /admin/todos
  redirectClose: /admin/todos
  form: { fields: { only_create: { type: text } } }
preview:
  form: { fields: { title: { type: text } } }
customMessages: { flashCreate: A, flashUpdate: B, flashDelete: C, notFound: D }
list:
  recordsPerPage: 10
  perPageOptions: [10, 20]
  noRecordsMessage: none
  recordUrl: "todos/:id"
  recordOnClick: "select(record)"
  showCheckboxes: true
  showSorting: true
  importable: true
  exportable: true
  bulkActions: [delete]
form:
  fields:
    title: { type: text, hint: hi }
`)
	logger, buf := captureLogger()
	loader := NewSchemaLoader(dir, true)
	loader.Logger = logger
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); strings.Contains(out, "resource schema key has no effect") || strings.Contains(out, "unknown resource schema key") {
		t.Fatalf("implemented keys warned: %s", out)
	}
}

func TestContractOnlyBulkActionsEmptyIsSupported(t *testing.T) {
	dir := t.TempDir()
	writeDXResource(t, dir, "todos.yaml", `
resource: todos
table: todos
label: Todos
list:
  bulkActions: []
`)
	logger, buf := captureLogger()
	loader := NewSchemaLoader(dir, true)
	loader.Logger = logger
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "list.bulkActions") {
		t.Fatalf("empty bulkActions warned: %s", buf.String())
	}
}
