package laravelgo

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newMultipartFile(t *testing.T, buf *bytes.Buffer, filename, content string) *multipart.Writer {
	t.Helper()
	mw := multipart.NewWriter(buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()
	return mw
}

func TestCSVFormulaInjectionNeutralized(t *testing.T) {
	cases := map[string]string{
		"=cmd|'/C calc'!A0": "'=cmd|'/C calc'!A0",
		"+1+1":              "'+1+1",
		"@SUM(A1)":          "'@SUM(A1)",
		"\tpayload":         "'\tpayload",
		"\rpayload":         "'\rpayload",
		" =cmd":             "' =cmd",
		"\n=cmd":            "'\n=cmd",
		"\uFEFF=cmd":        "'\uFEFF=cmd",
		" \t=cmd":           "' \t=cmd",
		"%cmd":              "'%cmd",
		"-cmd":              "'-cmd",
		"-5":                "-5",
		"обычный текст":     "обычный текст",
	}
	for in, want := range cases {
		if got := csvValue(in); got != want {
			t.Errorf("csvValue(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestImportValidatesRowsAgainstFormRules(t *testing.T) {
	yaml := `
resource: posts
table: posts
label: Posts
list:
  importable: true
  columns: [{ name: title }]
form:
  fields:
    title: { type: text, rules: "required|max:3" }
`
	repo := &recordingRepo{}
	_, mux := newAdapterFromYAML(t, "posts.yaml", yaml, repo, nil)
	code, body := postImport(t, mux, "title\nok\nlonger\n\n")
	if code != http.StatusOK {
		t.Fatalf("import code %d: %s", code, body)
	}
	var result ImportResult
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 1 {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "title") {
		t.Fatalf("errors = %#v", result.Errors)
	}
	if len(repo.createdRows) != 1 || repo.createdRows[0]["title"] != "ok" {
		t.Fatalf("created = %#v", repo.createdRows)
	}
}

func TestServeUploadReadAllowedUnlessUploadPermissionConfigured(t *testing.T) {
	yaml := `
resource: docs
table: docs
label: Docs
permissions:
  view: docs.view
  manage: docs.manage
list: { columns: [{ name: id }] }
`
	adapter, mux := newAdapterFromYAML(t, "docs.yaml", yaml, &fakeRepo{}, func(_ *http.Request, key string) bool {
		return key == "docs.manage"
	})
	adapter.UploadDir = t.TempDir()

	var buf bytes.Buffer
	mw := newMultipartFile(t, &buf, "hello.txt", "hello")
	r := httptest.NewRequest("POST", "/admin/upload?resource=docs", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", w.Code, w.Body.String())
	}
	var uploaded map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	url, _ := uploaded["url"].(string)
	if url == "" {
		t.Fatalf("upload response = %#v", uploaded)
	}

	// Reading the stored file must work without a resource query; the stored
	// name is the capability. Unknown resources stay forbidden.
	get := func(target string) int {
		r := httptest.NewRequest("GET", target, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	if code := get(url); code != http.StatusOK {
		t.Fatalf("serve without resource = %d", code)
	}
	if code := get(url + "?resource=docs"); code != http.StatusOK {
		t.Fatalf("serve with permitted resource = %d", code)
	}
	if code := get(url + "?resource=unknown"); code != http.StatusForbidden {
		t.Fatalf("serve with unknown resource = %d", code)
	}
}

func TestRelationActionAllowedFlags(t *testing.T) {
	no := false
	yes := true
	m := &RelationManager{AllowCreate: &no, AllowDetach: &yes}
	if relationActionAllowed(m, "create") {
		t.Fatal("allowCreate=false must block create")
	}
	if !relationActionAllowed(m, "detach") {
		t.Fatal("allowDetach=true must allow detach")
	}
	if !relationActionAllowed(nil, "create") {
		t.Fatal("nil manager must allow")
	}
	if !relationActionAllowed(&RelationManager{}, "detach") {
		t.Fatal("unset flags default to allow")
	}
}

func TestBreadcrumbLabelsFollowLocale(t *testing.T) {
	yaml := `
resource: posts
table: posts
label: Posts
list: { columns: [{ name: id }] }
`
	adapter, mux := newAdapterFromYAML(t, "posts.yaml", yaml, &fakeRepo{}, nil)
	adapter.Locale = "en"
	r := httptest.NewRequest("GET", "/admin/posts/create", nil)
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("create page: %d %s", w.Code, w.Body.String())
	}
	var page InertiaPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	crumbs, ok := page.Props["breadcrumbs"].([]any)
	if !ok || len(crumbs) != 2 {
		t.Fatalf("breadcrumbs = %#v", page.Props["breadcrumbs"])
	}
	last := crumbs[1].(map[string]any)["label"]
	if last != "Create" {
		t.Fatalf("breadcrumb = %#v, want Create", last)
	}
	adapter.Locale = "ru"
	r = httptest.NewRequest("GET", "/admin/posts/create", nil)
	r.Header.Set("X-Inertia", "true")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if got := page.Props["breadcrumbs"].([]any)[1].(map[string]any)["label"]; got != "Создание" {
		t.Fatalf("russian breadcrumb = %#v", got)
	}
}

func TestRelationPreloadsRecursesGroups(t *testing.T) {
	res := &Resource{List: &ListSchema{Filters: []Filter{
		{Name: "meta", Type: "group", Filters: []Filter{
			{Type: "relation", Model: "projects"},
			{Name: "inner", Type: "group", Filters: []Filter{
				{Type: "relation", Model: "tags"},
			}},
		}},
	}}}
	got := RelationPreloads(res)
	if len(got) != 2 || got[0] != "projects" || got[1] != "tags" {
		t.Fatalf("preloads = %#v", got)
	}
}

func TestDefaultSortCanonicalDirWins(t *testing.T) {
	res := &Resource{Resource: "t", Table: "t", List: &ListSchema{
		DefaultSort: &Sort{Field: "created_at", Dir: "asc", Direction: "desc"},
	}}
	q := ParseListQuery(httptest.NewRequest("GET", "/admin/t", nil), res)
	if q.Dir != "asc" {
		t.Fatalf("canonical dir should win over alias, got %q", q.Dir)
	}
}

func TestLoadFilterRelationOptionsRecursesGroups(t *testing.T) {
	res := &Resource{List: &ListSchema{Filters: []Filter{
		{Name: "project_id", Type: "relation", Model: "projects"},
		{Name: "meta", Type: "group", Filters: []Filter{
			{Name: "nested_project", Type: "relation", Model: "projects"},
			{Name: "inner", Type: "group", Filters: []Filter{
				{Name: "deep_project", Type: "relation", Model: "projects"},
			}},
		}},
	}}}
	a := &Adapter{Repo: &fakeRepo{}}
	got := a.loadFilterRelationOptions(context.Background(), res)
	for _, name := range []string{"project_id", "nested_project", "deep_project"} {
		if len(got[name]) != 1 || got[name][0].Label != "Alpha" {
			t.Fatalf("%s options = %#v", name, got[name])
		}
	}
}
