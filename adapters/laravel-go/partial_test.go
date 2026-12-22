package laravelgo

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writePartialFile writes a slash-separated name under root, creating parents.
func writePartialFile(t *testing.T, root, name, content string) string {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return target
}

func partialTestResource(fields map[string]FieldSchema) *Resource {
	return &Resource{Resource: "todos", Table: "todos", Label: "Todos", Form: &FormSchema{Fields: fields}}
}

func TestPrepareFormPartialsRendersGoTemplate(t *testing.T) {
	root := t.TempDir()
	writePartialFile(t, root, "partials/x.htm", `<p>{{ .Record.name }}</p>`)
	a := &Adapter{ResourceDir: root, Env: "local"}
	res := partialTestResource(map[string]FieldSchema{
		"body": {Type: "partial", Path: "$/partials/x.htm"},
	})
	a.prepareFormPartials(res, map[string]any{"name": "Widget"}, "edit")
	if got := res.Form.Fields["body"].Html; got != "<p>Widget</p>" {
		t.Fatalf("html = %q, want %q", got, "<p>Widget</p>")
	}
}

func TestPrepareFormPartialsCreateRecordNil(t *testing.T) {
	root := t.TempDir()
	writePartialFile(t, root, "x.htm", `<p>{{ if .Record }}has{{ else }}empty{{ end }}</p>`)
	a := &Adapter{ResourceDir: root, Env: "local"}
	res := partialTestResource(map[string]FieldSchema{
		"body": {Type: "partial", Path: "$/x.htm"},
	})
	a.prepareFormPartials(res, nil, "create")
	if got := res.Form.Fields["body"].Html; got != "<p>empty</p>" {
		t.Fatalf("html = %q, want %q", got, "<p>empty</p>")
	}
}

func TestPrepareFormPartialsEscapesRecordValues(t *testing.T) {
	root := t.TempDir()
	writePartialFile(t, root, "x.htm", `<p>{{ .Record.name }}</p>`)
	a := &Adapter{ResourceDir: root, Env: "local"}
	res := partialTestResource(map[string]FieldSchema{
		"body": {Type: "partial", Path: "$/x.htm"},
	})
	a.prepareFormPartials(res, map[string]any{"name": `<script>alert(1)</script>`}, "edit")
	got := res.Form.Fields["body"].Html
	if strings.Contains(got, "<script>") {
		t.Fatalf("record value was not escaped: %q", got)
	}
	if !strings.Contains(got, "&lt;script&gt;") {
		t.Fatalf("escaped value missing: %q", got)
	}
}

func TestPrepareFormPartialsWalksTabsAndNestedForms(t *testing.T) {
	root := t.TempDir()
	writePartialFile(t, root, "tab.htm", `tab:{{ .FieldName }}`)
	writePartialFile(t, root, "nested.htm", `nested:{{ .Record.id }}`)
	a := &Adapter{ResourceDir: root, Env: "local"}
	res := partialTestResource(map[string]FieldSchema{
		"items": {Type: "repeater", Form: map[string]FieldSchema{
			"inner": {Type: "partial", Path: "$/nested.htm"},
		}},
	})
	res.Form.Tabs = map[string]map[string]FieldSchema{
		"Main": {"tabbed": {Type: "partial", Path: "$/tab.htm"}},
	}
	res.Form.SecondaryTabs = map[string]map[string]FieldSchema{
		"Extra": {"extra": {Type: "partial", Path: "$/tab.htm"}},
	}
	// A reference to the source map proves prepareFormPartials clones before it
	// writes: the loader's cached resource must stay untouched.
	sourceFields := res.Form.Fields
	a.prepareFormPartials(res, map[string]any{"id": 7}, "edit")

	if got := res.Form.Tabs["Main"]["tabbed"].Html; got != "tab:tabbed" {
		t.Fatalf("tab html = %q", got)
	}
	if got := res.Form.SecondaryTabs["Extra"]["extra"].Html; got != "tab:extra" {
		t.Fatalf("secondary tab html = %q", got)
	}
	if got := res.Form.Fields["items"].Form["inner"].Html; got != "nested:7" {
		t.Fatalf("nested html = %q", got)
	}
	if got := sourceFields["items"].Form["inner"].Html; got != "" {
		t.Fatalf("source form was mutated: %q", got)
	}
}

func TestResolvePartialPathSymbols(t *testing.T) {
	root := t.TempDir()
	a := &Adapter{ResourceDir: root}
	want := filepath.Join(root, "partials", "x.htm")
	// October symbols all resolve against the adapter's single resource root:
	// $/ is the plugins root, @/ the current plugin and ~/ the app root.
	for _, raw := range []string{"$/partials/x.htm", "@/partials/x.htm", "~/partials/x.htm", "partials/x.htm"} {
		got, err := a.ResolvePartialPath(raw)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if got != want {
			t.Fatalf("%s -> %q, want %q", raw, got, want)
		}
	}
}

func TestResolvePartialPathRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	a := &Adapter{ResourceDir: root}
	for _, raw := range []string{
		"$/../secret.htm",
		"$/partials/../../secret.htm",
		"../secret.htm",
		"$/partials/./../../secret.htm",
	} {
		if got, err := a.ResolvePartialPath(raw); err == nil {
			t.Fatalf("%q resolved to %q, want error", raw, got)
		}
	}
}

func TestPartialTraversalDoesNotLeakFile(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "resources")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "secret.htm"), []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{ResourceDir: root, Env: "local"}
	res := partialTestResource(map[string]FieldSchema{
		"body": {Type: "partial", Path: "$/../secret.htm"},
	})
	a.prepareFormPartials(res, nil, "edit")
	got := res.Form.Fields["body"].Html
	if strings.Contains(got, "TOP-SECRET") {
		t.Fatalf("traversal leaked file content: %q", got)
	}
	if !strings.Contains(got, "escapes") {
		t.Fatalf("expected a traversal error, got %q", got)
	}
}

// linkDir creates a directory link link -> target: a junction on Windows
// (mklink /J needs no admin rights), a symlink elsewhere. The test is skipped
// with the platform's reason when the link cannot be created.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("cannot create a junction: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}
}

func TestResolvePartialPathRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writePartialFile(t, outside, "secret.htm", "SECRET")
	linkDir(t, outside, filepath.Join(root, "link"))
	a := &Adapter{ResourceDir: root}
	if got, err := a.ResolvePartialPath("$/link/secret.htm"); err == nil {
		t.Fatalf("link escape resolved to %q, want error", got)
	}
}

func TestPartialLinkEscapeDoesNotLeakFile(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writePartialFile(t, outside, "secret.htm", "TOP-SECRET")
	linkDir(t, outside, filepath.Join(root, "link"))
	a := &Adapter{ResourceDir: root, Env: "local"}
	res := partialTestResource(map[string]FieldSchema{
		"body": {Type: "partial", Path: "$/link/secret.htm"},
	})
	a.prepareFormPartials(res, nil, "edit")
	got := res.Form.Fields["body"].Html
	if strings.Contains(got, "TOP-SECRET") {
		t.Fatalf("link escape leaked file content: %q", got)
	}
	if !strings.Contains(got, "escapes") {
		t.Fatalf("expected an escape error, got %q", got)
	}
}

func TestResolvePartialPathRejectsAbsoluteForms(t *testing.T) {
	root := t.TempDir()
	a := &Adapter{ResourceDir: root}
	var raws []string
	if runtime.GOOS == "windows" {
		// Drive-letter and UNC paths carry a volume; they must never be
		// treated as relative to ResourceDir.
		raws = []string{`C:\Windows\win.ini`, `C:/Windows/win.ini`, `\\server\share\secret.htm`}
	}
	for _, raw := range raws {
		if got, err := a.ResolvePartialPath(raw); err == nil {
			t.Fatalf("%q resolved to %q, want error", raw, got)
		}
	}
}

func TestResolvePartialPathLeadingSlashesAreRelative(t *testing.T) {
	// Documented behavior: leading slashes are stripped, so "/x" and "//x"
	// point inside ResourceDir, never at the filesystem root or a UNC share.
	root := t.TempDir()
	a := &Adapter{ResourceDir: root}
	want := filepath.Join(root, "partials", "x.htm")
	for _, raw := range []string{"/partials/x.htm", "//partials/x.htm", "///partials/x.htm"} {
		got, err := a.ResolvePartialPath(raw)
		if err != nil {
			t.Fatalf("%q: %v", raw, err)
		}
		if got != want {
			t.Fatalf("%q -> %q, want %q", raw, got, want)
		}
	}
}

func TestPartialRenderNegativeCases(t *testing.T) {
	root := t.TempDir()
	writePartialFile(t, root, "big.htm", strings.Repeat("x", maxPartialBytes+1))
	writePartialFile(t, root, "exact.htm", strings.Repeat("x", maxPartialBytes))
	writePartialFile(t, root, "bad.htm", `{{ .Record.`)
	writePartialFile(t, root, "dir.htm/inner.htm", "inside")
	writePartialFile(t, root, "notes.txt", "text")
	writePartialFile(t, root, "missing-template.htm", `{{ template "missing" . }}`)
	writePartialFile(t, root, "defined.htm", `{{ define "block" }}defined{{ end }}{{ template "block" . }}`)
	a := &Adapter{ResourceDir: root, Env: "local"}

	cases := []struct{ path, want string }{
		{"$/big.htm", "too large"},
		{"$/bad.htm", "parse"},
		{"$/dir.htm", "is a directory"},
		{"$/notes.txt", "unsupported file type"},
		{"$/missing-template.htm", "execute"},
	}
	for _, tc := range cases {
		res := partialTestResource(map[string]FieldSchema{"body": {Type: "partial", Path: tc.path}})
		a.prepareFormPartials(res, nil, "edit")
		if got := res.Form.Fields["body"].Html; !strings.Contains(got, tc.want) {
			t.Errorf("%s: html = %q, want an error containing %q", tc.path, got, tc.want)
		}
	}

	// Exactly at the cap still renders, and define/template blocks work.
	res := partialTestResource(map[string]FieldSchema{
		"body":    {Type: "partial", Path: "$/exact.htm"},
		"defined": {Type: "partial", Path: "$/defined.htm"},
	})
	a.prepareFormPartials(res, nil, "edit")
	if got := res.Form.Fields["body"].Html; got != strings.Repeat("x", maxPartialBytes) {
		t.Errorf("a file exactly at the cap must render, got %d bytes / %q", len(got), got[:min(len(got), 40)])
	}
	if got := res.Form.Fields["defined"].Html; got != "defined" {
		t.Errorf("define/template html = %q, want %q", got, "defined")
	}
}

func TestPartialRendererHookOverridesDefault(t *testing.T) {
	// No ResourceDir: the hook must fully replace the built-in renderer.
	a := &Adapter{Env: "local"}
	var seen PartialContext
	a.PartialRenderer = func(path string, ctx PartialContext) (template.HTML, error) {
		seen = ctx
		return template.HTML("<i>hook:" + path + "</i>"), nil
	}
	res := partialTestResource(map[string]FieldSchema{
		"body": {Type: "partial", Path: "$/custom.htm"},
	})
	a.prepareFormPartials(res, map[string]any{"name": "N"}, "edit")

	if got := res.Form.Fields["body"].Html; got != "<i>hook:$/custom.htm</i>" {
		t.Fatalf("html = %q", got)
	}
	if seen.Path != "$/custom.htm" || seen.FieldName != "body" || seen.Mode != "edit" {
		t.Fatalf("context = %+v", seen)
	}
	if seen.Resource != res || seen.Record["name"] != "N" {
		t.Fatalf("context resource/record = %+v", seen)
	}
}

func TestPartialRenderErrorDevShowsTextProductionPlaceholder(t *testing.T) {
	root := t.TempDir()
	devLogger, devBuf := captureLogger()
	dev := &Adapter{ResourceDir: root, Env: "local", Logger: devLogger}
	devRes := partialTestResource(map[string]FieldSchema{"body": {Type: "partial", Path: "$/missing.htm"}})
	dev.prepareFormPartials(devRes, nil, "edit")
	devHTML := devRes.Form.Fields["body"].Html
	if !strings.Contains(devHTML, "qs-partial-error") || !strings.Contains(devHTML, "missing.htm") {
		t.Fatalf("dev error not visible: %q", devHTML)
	}
	if !strings.Contains(devBuf.String(), "partial render failed") {
		t.Fatalf("dev error not logged: %s", devBuf.String())
	}

	prodLogger, prodBuf := captureLogger()
	prod := &Adapter{ResourceDir: root, Env: "production", Logger: prodLogger}
	prodRes := partialTestResource(map[string]FieldSchema{"body": {Type: "partial", Path: "$/missing.htm"}})
	prod.prepareFormPartials(prodRes, nil, "edit")
	if got := prodRes.Form.Fields["body"].Html; got != "Partial: $/missing.htm" {
		t.Fatalf("production placeholder = %q", got)
	}
	if !strings.Contains(prodBuf.String(), "partial render failed") {
		t.Fatalf("production error not logged: %s", prodBuf.String())
	}
}

func TestPartialHookErrorIsHandled(t *testing.T) {
	logger, buf := captureLogger()
	a := &Adapter{Env: "local", Logger: logger}
	a.PartialRenderer = func(string, PartialContext) (template.HTML, error) {
		return "", fmt.Errorf("hook boom")
	}
	res := partialTestResource(map[string]FieldSchema{"body": {Type: "partial", Path: "$/x.htm"}})
	a.prepareFormPartials(res, nil, "edit")
	if got := res.Form.Fields["body"].Html; !strings.Contains(got, "hook boom") {
		t.Fatalf("hook error not visible: %q", got)
	}
	if !strings.Contains(buf.String(), "partial render failed") {
		t.Fatalf("hook error not logged: %s", buf.String())
	}
}

func TestPartialPHPIsNotExecuted(t *testing.T) {
	root := t.TempDir()
	writePartialFile(t, root, "evil.php", `<?php echo "PWNED"; ?>`)
	a := &Adapter{ResourceDir: root, Env: "local"}
	res := partialTestResource(map[string]FieldSchema{"body": {Type: "partial", Path: "$/evil.php"}})
	a.prepareFormPartials(res, nil, "edit")
	got := res.Form.Fields["body"].Html
	if strings.Contains(got, "PWNED") {
		t.Fatalf("PHP was executed: %q", got)
	}
	if !strings.Contains(got, "PHP is not executed") {
		t.Fatalf("expected a PHP error, got %q", got)
	}
}

func TestPartialWithoutResourceDir(t *testing.T) {
	a := &Adapter{Env: "local"}
	res := partialTestResource(map[string]FieldSchema{"body": {Type: "partial", Path: "$/x.htm"}})
	a.prepareFormPartials(res, nil, "edit")
	if got := res.Form.Fields["body"].Html; !strings.Contains(got, "ResourceDir") {
		t.Fatalf("expected a ResourceDir error, got %q", got)
	}
}

const partialTodosYAML = `
resource: todos
table: todos
label: Todos
form:
  fields:
    body: { type: partial, path: $/partials/_body.htm }
`

// partialAdapter wires a real loader + routes around one partial field.
func partialAdapter(t *testing.T, env, resourceDir string) *Adapter {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "todos.yaml"), []byte(partialTodosYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	return &Adapter{
		Loader: loader, Repo: &fakeRepo{}, Hooks: NewHooks(),
		Perms:       func(*http.Request, string) bool { return true },
		BaseURL:     "/admin",
		Env:         env,
		ResourceDir: resourceDir,
	}
}

func getFormProps(t *testing.T, a *Adapter) (int, map[string]any) {
	t.Helper()
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	r := httptest.NewRequest(http.MethodGet, "/admin/todos/1/edit", nil)
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	var page InertiaPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatalf("page json: %v (body %s)", err, w.Body.String())
	}
	return w.Code, page.Props
}

func formPartialHTML(t *testing.T, props map[string]any) string {
	t.Helper()
	resource, ok := props["resource"].(map[string]any)
	if !ok {
		t.Fatalf("resource prop = %#v", props["resource"])
	}
	form := resource["form"].(map[string]any)
	fields := form["fields"].(map[string]any)
	body := fields["body"].(map[string]any)
	html, _ := body["html"].(string)
	return html
}

func TestFormPageRendersPartialIntoHtmlProp(t *testing.T) {
	root := t.TempDir()
	writePartialFile(t, root, "partials/_body.htm", `<p>{{ .Record.serial }}</p>`)
	a := partialAdapter(t, "local", root)
	code, props := getFormProps(t, a)
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if got := formPartialHTML(t, props); got != "<p>SN-1</p>" {
		t.Fatalf("html prop = %q", got)
	}
}

func TestFormPagePartialErrorDoesNotFailRequest(t *testing.T) {
	logger, buf := captureLogger()
	a := partialAdapter(t, "production", t.TempDir())
	a.Logger = logger
	code, props := getFormProps(t, a)
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if got := formPartialHTML(t, props); got != "Partial: $/partials/_body.htm" {
		t.Fatalf("html prop = %q", got)
	}
	if !strings.Contains(buf.String(), "partial render failed") {
		t.Fatalf("error not logged: %s", buf.String())
	}
}
