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

type recordingRepo struct {
	fakeRepo
	createdRows []map[string]any
}

func (r *recordingRepo) Create(ctx context.Context, res *Resource, data map[string]any) (any, error) {
	r.createdRows = append(r.createdRows, data)
	return len(r.createdRows), nil
}

const importExportYAML = `
resource: posts
table: posts
label: Posts
permissions:
  view: posts.view
  manage: posts.manage
  modelCreate: posts.create
list:
  exportable: true
  importable: true
  columns:
    - { name: id }
    - { name: title }
    - { name: project.name }
form:
  fields:
    title: { type: text }
    body: { type: textarea }
`

func TestExportCSVHonorsListSelection(t *testing.T) {
	repo := &fakeRepo{
		list: []map[string]any{
			{"id": 1, "title": "Первый", "project": map[string]any{"name": "Альфа"}},
			{"id": 2, "title": "Second", "project": map[string]any{"name": "Beta"}},
		},
		total: 2,
	}
	_, mux := newAdapterFromYAML(t, "posts.yaml", importExportYAML, repo, nil)

	r := httptest.NewRequest("GET", "/admin/posts/export?search=Перв&sort=title&dir=asc", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("export code %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/csv") {
		t.Fatalf("content type %q", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".csv") {
		t.Fatalf("content disposition %q", cd)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "\uFEFF") {
		t.Fatal("CSV should start with a UTF-8 BOM")
	}
	body = strings.TrimPrefix(body, "\uFEFF")
	lines := strings.Split(strings.TrimSpace(body), "\n")
	wantHeader := "id,title,project.name"
	if lines[0] != wantHeader {
		t.Fatalf("header = %q, want %q", lines[0], wantHeader)
	}
	if len(lines) != 3 || lines[1] != "1,Первый,Альфа" {
		t.Fatalf("lines = %#v", lines)
	}
}

func TestExportRequiresOptIn(t *testing.T) {
	yaml := `
resource: posts
table: posts
label: Posts
list:
  columns: [{ name: id }]
`
	_, mux := newAdapterFromYAML(t, "posts.yaml", yaml, &fakeRepo{}, nil)
	r := httptest.NewRequest("GET", "/admin/posts/export", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("export without exportable = %d", w.Code)
	}
}

func TestImportCSVCreatesRowsAndSkipsEmpty(t *testing.T) {
	repo := &recordingRepo{}
	_, mux := newAdapterFromYAML(t, "posts.yaml", importExportYAML, repo, func(_ *http.Request, key string) bool {
		return key == "posts.view" || key == "posts.manage" || key == "posts.create"
	})

	code, body := postImport(t, mux, "title,body,unknown\nНовый,Текст,x\n\n,,\n")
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
	if len(repo.createdRows) != 1 {
		t.Fatalf("created = %#v", repo.createdRows)
	}
	created := repo.createdRows[0]
	if created["title"] != "Новый" || created["body"] != "Текст" {
		t.Fatalf("created row = %#v", created)
	}
	if _, ok := created["unknown"]; ok {
		t.Fatalf("unknown CSV column should be ignored: %#v", created)
	}
}

func TestImportRequiresModelCreatePermission(t *testing.T) {
	_, mux := newAdapterFromYAML(t, "posts.yaml", importExportYAML, &recordingRepo{}, func(_ *http.Request, key string) bool {
		return key == "posts.view" || key == "posts.manage"
	})
	code, _ := postImport(t, mux, "title\nX\n")
	if code != http.StatusForbidden {
		t.Fatalf("import without modelCreate = %d", code)
	}
}

func TestImportIncludesTabAndSecondaryTabFields(t *testing.T) {
	yaml := `
resource: posts
table: posts
label: Posts
list:
  importable: true
  columns: [{ name: title }]
form:
  tabs:
    Main:
      title: { type: text, rules: "required" }
      subtitle: { type: text }
  secondaryTabs:
    Extra:
      body: { type: textarea }
`
	repo := &recordingRepo{}
	_, mux := newAdapterFromYAML(t, "posts.yaml", yaml, repo, nil)
	code, body := postImport(t, mux, "title,subtitle,body\nЗаголовок,Подзаголовок,Текст\n")
	if code != http.StatusOK {
		t.Fatalf("import code %d: %s", code, body)
	}
	var result ImportResult
	if err := json.Unmarshal([]byte(body), &result); err != nil {
		t.Fatal(err)
	}
	if result.Imported != 1 || result.Skipped != 0 {
		t.Fatalf("result = %+v", result)
	}
	created := repo.createdRows[0]
	if created["title"] != "Заголовок" || created["subtitle"] != "Подзаголовок" || created["body"] != "Текст" {
		t.Fatalf("created = %#v", created)
	}
}

func TestImportAcceptsRawCSVBody(t *testing.T) {
	repo := &recordingRepo{}
	_, mux := newAdapterFromYAML(t, "posts.yaml", importExportYAML, repo, nil)
	r := httptest.NewRequest("POST", "/admin/posts/import", strings.NewReader("title\nRaw\n"))
	r.Header.Set("Content-Type", "text/csv")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("raw import code %d: %s", w.Code, w.Body.String())
	}
	if len(repo.createdRows) != 1 || repo.createdRows[0]["title"] != "Raw" {
		t.Fatalf("created = %#v", repo.createdRows)
	}
}

func postImport(t *testing.T, mux *http.ServeMux, csvContent string) (int, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "rows.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte(csvContent)); err != nil {
		t.Fatal(err)
	}
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/admin/posts/import", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}
