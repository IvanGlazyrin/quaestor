package laravelgo

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newAdapterFromYAML builds a fully routed adapter from one resource file.
func newAdapterFromYAML(t *testing.T, name, content string, repo Repository, perms PermissionChecker) (*Adapter, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	adapter := &Adapter{Loader: loader, Repo: repo, Perms: perms, Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	mux := http.NewServeMux()
	adapter.RegisterRoutes(mux)
	return adapter, mux
}

const withModelPermissionsYAML = `
resource: docs
table: docs
label: Docs
permissions:
  view: docs.view
  manage: docs.manage
  modelView: docs.model.view
  modelCreate: docs.model.create
  modelUpdate: docs.model.update
  modelDelete: docs.model.delete
list:
  columns:
    - { name: id, sortable: true }
form:
  fields:
    title: { type: text }
`

func TestModelPermissionsEnforced(t *testing.T) {
	allowed := map[string]bool{"docs.view": true, "docs.manage": true}
	perms := func(_ *http.Request, key string) bool { return allowed[key] }
	_, mux := newAdapterFromYAML(t, "docs.yaml", withModelPermissionsYAML, &fakeRepo{}, perms)

	do := func(method, path string) int {
		r := httptest.NewRequest(method, path, nil)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}

	// Controller-level view/manage are not enough: October model* keys gate
	// index, create, edit and delete.
	if code := do("GET", "/admin/docs"); code != http.StatusForbidden {
		t.Fatalf("index without modelView: %d", code)
	}
	if code := do("GET", "/admin/docs/create"); code != http.StatusForbidden {
		t.Fatalf("create without modelCreate: %d", code)
	}

	allowed["docs.model.view"] = true
	if code := do("GET", "/admin/docs"); code != http.StatusOK {
		t.Fatalf("index with modelView: %d", code)
	}
	if code := do("GET", "/admin/docs/create"); code != http.StatusForbidden {
		t.Fatalf("create still forbidden: %d", code)
	}

	allowed["docs.model.create"] = true
	if code := do("GET", "/admin/docs/create"); code != http.StatusOK {
		t.Fatalf("create with modelCreate: %d", code)
	}

	if code := do("GET", "/admin/docs/1/edit"); code != http.StatusForbidden {
		t.Fatalf("edit without modelUpdate: %d", code)
	}
	if code := do("DELETE", "/admin/docs/1"); code != http.StatusForbidden {
		t.Fatalf("delete without modelDelete: %d", code)
	}
}

func TestRequirePermissionRequiredPermissions(t *testing.T) {
	yaml := `
resource: docs
table: docs
label: Docs
requiredPermissions: [features.docs]
list: { columns: [{ name: id }] }
`
	_, mux := newAdapterFromYAML(t, "docs.yaml", yaml, &fakeRepo{}, func(_ *http.Request, key string) bool {
		return key == "features.docs.disabled"
	})
	r := httptest.NewRequest("GET", "/admin/docs", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("requiredPermissions should be enforced, got %d", w.Code)
	}
}

func TestNavigationInjectionAndFiltering(t *testing.T) {
	static := []NavigationGroup{{
		Label: "Main",
		Items: []NavigationItem{
			{Resource: "b", Label: "B", URL: "/b", Permission: "b.view", Order: 20},
			{Resource: "a", Label: "A", URL: "/a", Permission: "a.view", Order: 10},
			{Resource: "hidden", Label: "Hidden", URL: "/hidden", Permission: "hidden.view", Order: 30},
		},
	}, {
		Label: "Empty",
		Items: []NavigationItem{{Resource: "x", Label: "X", URL: "/x", Permission: "x.view"}},
	}}
	a := &Adapter{Navigation: static, Perms: func(_ *http.Request, key string) bool {
		return key == "a.view" || key == "b.view"
	}}
	req := httptest.NewRequest("GET", "/admin", nil)
	got := a.navigation(req)
	if len(got) != 1 || got[0].Label != "Main" {
		t.Fatalf("groups = %+v", got)
	}
	if len(got[0].Items) != 2 || got[0].Items[0].Resource != "a" || got[0].Items[1].Resource != "b" {
		t.Fatalf("items not filtered/sorted: %+v", got[0].Items)
	}

	// Filtering must not mutate the caller's static tree.
	if len(static[0].Items) != 3 || static[0].Items[0].Resource != "b" {
		t.Fatalf("static navigation mutated: %+v", static[0].Items)
	}

	// Per-request builder wins over the static tree.
	a.NavigationFunc = func(*http.Request) []NavigationGroup {
		return []NavigationGroup{{Label: "Dynamic", Items: []NavigationItem{{Resource: "a", Label: "A", URL: "/a"}}}}
	}
	got = a.navigation(req)
	if len(got) != 1 || got[0].Label != "Dynamic" {
		t.Fatalf("NavigationFunc not preferred: %+v", got)
	}
}

func TestListOptionsFromOctoberSchema(t *testing.T) {
	yaml := `
resource: posts
table: posts
label: Posts
list:
  recordsPerPage: 25
  perPageOptions: [10, 25, 50]
  noRecordsMessage: "Пусто"
  recordUrl: "posts/post/update/:id"
  recordOnClick: "posts/post/update/:id"
  showCheckboxes: false
  showSorting: false
  showSetup: true
  showPageNumbers: false
  columns:
    - { name: id, invisible: true, width: "80px", cssClass: "id-col" }
    - { name: price, type: currency, currency: EUR, format: "€ #,##0.00" }
  filters:
    created_at: { type: daterange }
    meta:
      type: group
      filters:
        qty: { type: number }
`
	_, mux := newAdapterFromYAML(t, "posts.yaml", yaml, &fakeRepo{}, nil)
	r := httptest.NewRequest("GET", "/admin/posts", nil)
	r.Header.Set("X-Inertia", "true")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("index: %d %s", w.Code, w.Body.String())
	}
	var page InertiaPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	list := page.Props["resource"].(map[string]any)["list"].(map[string]any)
	checks := map[string]any{
		"recordsPerPage":   float64(25),
		"noRecordsMessage": "Пусто",
		"recordUrl":        "posts/post/update/:id",
		"showCheckboxes":   false,
		"showSorting":      false,
	}
	for key, want := range checks {
		if got := list[key]; got != want {
			t.Errorf("%s = %#v, want %#v", key, got, want)
		}
	}
	opts, ok := list["perPageOptions"].([]any)
	if !ok || len(opts) != 3 {
		t.Fatalf("perPageOptions = %#v", list["perPageOptions"])
	}
	cols := list["columns"].([]any)
	first := cols[0].(map[string]any)
	if first["invisible"] != true || first["width"] != "80px" || first["cssClass"] != "id-col" {
		t.Fatalf("column options lost: %#v", first)
	}
	second := cols[1].(map[string]any)
	if second["currency"] != "EUR" || second["format"] != "€ #,##0.00" {
		t.Fatalf("currency column options lost: %#v", second)
	}
	if got := page.Props["canCreate"]; got != true {
		t.Fatalf("canCreate with nil perms = %#v", got)
	}
}

func TestParseListQueryPerPageLimits(t *testing.T) {
	res := &Resource{Resource: "todos", Table: "todos", List: &ListSchema{RecordsPerPage: 25}}
	q := ParseListQuery(httptest.NewRequest("GET", "/admin/todos", nil), res)
	if q.PerPage != 25 {
		t.Fatalf("recordsPerPage default = %d", q.PerPage)
	}

	res.List.RecordsPerPage = 0
	res.List.PerPage = 10
	q = ParseListQuery(httptest.NewRequest("GET", "/admin/todos?perPage=10000", nil), res)
	if q.PerPage != maxPerPage {
		t.Fatalf("perPage should be capped at %d, got %d", maxPerPage, q.PerPage)
	}

	res.List.DefaultSort = &Sort{Column: "id", Direction: "desc"}
	q = ParseListQuery(httptest.NewRequest("GET", "/admin/todos", nil), res)
	if q.Sort != "id" || q.Dir != "desc" {
		t.Fatalf("October defaultSort aliases not applied: %+v", q)
	}
}

func TestBuildSelectDateRangeNumberAndGroupFilters(t *testing.T) {
	res := &Resource{
		Resource: "todos", Table: "todos",
		List: &ListSchema{
			Columns: []Column{{Name: "created_at"}, {Name: "qty"}, {Name: "serial"}, {Name: "meta"}},
			Filters: []Filter{
				{Name: "created_at", Type: "daterange"},
				{Name: "qty", Type: "number"},
				{Name: "serial", Type: "text"},
				{Name: "meta", Type: "group", Filters: []Filter{{Name: "qty", Type: "number"}}},
			},
		},
	}
	r := httptest.NewRequest("GET", "/admin/todos?filters[created_at]=2024-01-01|2024-01-31&filters[qty]=5&filters[serial]=A&filters[meta]=ignored", nil)
	q := ParseListQuery(r, res)
	if q.Filters["created_at"] != "2024-01-01|2024-01-31" || q.Filters["qty"] != "5" {
		t.Fatalf("filters = %#v", q.Filters)
	}

	sql, _, args, _ := BuildSelect(res, q, DialectPostgres)
	if !strings.Contains(sql, `"todos"."created_at" >= $1`) || !strings.Contains(sql, `"todos"."created_at" <= $2`) {
		t.Fatalf("daterange SQL missing: %s", sql)
	}
	if !strings.Contains(sql, `"todos"."qty" = $3`) {
		t.Fatalf("number filter SQL missing: %s", sql)
	}
	if !strings.Contains(sql, `"todos"."serial" LIKE $4`) {
		t.Fatalf("text filter SQL missing: %s", sql)
	}
	if strings.Contains(sql, `"meta"`) {
		t.Fatalf("group filter leaked into SQL: %s", sql)
	}
	want := []string{"2024-01-01", "2024-01-31", "5", "%A%"}
	if len(args) < len(want) {
		t.Fatalf("args = %#v", args)
	}
	for i, w := range want {
		if args[i] != w {
			t.Fatalf("args[%d] = %#v, want %q", i, args[i], w)
		}
	}

	// A group filter is allowed by the whitelist but its own value is skipped;
	// nested filter names remain usable directly.
	nested := ParseListQuery(httptest.NewRequest("GET", "/admin/todos?filters[qty]=9", nil), res)
	if nested.Filters["qty"] != "9" {
		t.Fatalf("nested group filter not whitelisted: %#v", nested.Filters)
	}
}

func TestRelationRepositoryUpdatePivotReturnsPivotData(t *testing.T) {
	repo := relationTestDB(t)
	owner := &Resource{Resource: "todos", Table: "todos"}
	m := pivotRelation()
	m.PivotFields[0].Name = "amount"
	rc := RelationContext{Manager: &m, Owner: owner, OwnerID: "10"}

	attached, err := repo.Related(t.Context(), rc)
	if err != nil || len(attached) != 1 {
		t.Fatalf("attached=%v err=%v", attached, err)
	}
	pivot, ok := attached[0]["_pivot"].(map[string]any)
	if !ok || toString(pivot["amount"]) != "5" {
		t.Fatalf("pivot data missing: %#v", attached[0])
	}

	if err := repo.UpdatePivot(t.Context(), rc, "1", map[string]any{"amount": 9}); err != nil {
		t.Fatal(err)
	}
	attached, err = repo.Related(t.Context(), rc)
	if err != nil || len(attached) != 1 {
		t.Fatalf("attached=%v err=%v", attached, err)
	}
	pivot = attached[0]["_pivot"].(map[string]any)
	if toString(pivot["amount"]) != "9" {
		t.Fatalf("pivot not updated: %#v", pivot)
	}

	hasMany := RelationManager{Kind: "hasMany", RelatedTable: "tags", ForeignKey: "todo_id"}
	if err := repo.UpdatePivot(t.Context(), RelationContext{Manager: &hasMany, Owner: owner, OwnerID: "10"}, "1", nil); err == nil {
		t.Fatal("UpdatePivot should reject non-pivot relations")
	}
}

func TestUploadRequiresResourcePermission(t *testing.T) {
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

	upload := func(target string) int {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, err := mw.CreateFormFile("file", "hello.txt")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte("hello"))
		_ = mw.Close()
		r := httptest.NewRequest("POST", target, &buf)
		r.Header.Set("Content-Type", mw.FormDataContentType())
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}

	if code := upload("/admin/upload?resource=docs"); code != http.StatusOK {
		t.Fatalf("scoped upload: %d", code)
	}
	if code := upload("/admin/upload"); code != http.StatusForbidden {
		t.Fatalf("unscoped upload must fail closed: %d", code)
	}
	if code := upload("/admin/upload?resource=unknown"); code != http.StatusForbidden {
		t.Fatalf("unknown resource upload: %d", code)
	}
}
