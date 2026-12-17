package laravelgo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const redirectYAML = `
resource: todos
table: todos
label: Todos
create:
  redirect: "todos/:id/edit"
  redirectClose: "todos/:id"
update:
  redirect: "/absolute/:id/check"
  redirectClose: "todos/:id/preview"
form:
  fields:
    serial: { type: text }
`

const defaultRedirectYAML = `
resource: notes
table: notes
label: Notes
defaultRedirect: "notes/:id"
form:
  fields:
    title: { type: text }
`

// redirectPartsYAML puts `:id` in the path, in a query value and in a second
// query value, so one request pins the escaping of every target part.
const redirectPartsYAML = `
resource: items
table: items
label: Items
create:
  redirect: "items/:id/edit?next=/items/:id&note=:id"
form:
  fields:
    title: { type: text }
`

// idRepo returns a fixed id from Create, letting a test drive hostile record
// ids through the redirect templates.
type idRepo struct {
	fakeRepo
	id any
}

func (r *idRepo) Create(ctx context.Context, res *Resource, data map[string]any) (any, error) {
	return r.id, nil
}

func newRedirectAdapter(t *testing.T, repo Repository) (*Adapter, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"todos.yaml": redirectYAML,
		"notes.yaml": defaultRedirectYAML,
		"items.yaml": redirectPartsYAML,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{Loader: loader, Repo: repo, Hooks: NewHooks(), BaseURL: "/admin", Env: "local"}
	mux := http.NewServeMux()
	a.RegisterRoutes(mux)
	return a, mux
}

// TestRedirectTemplatesResolveIDAndBaseURL pins October redirect semantics on
// store/update: `:id` is replaced with the saved record id and a relative
// target is resolved against BaseURL, never against the current request path.
func TestRedirectTemplatesResolveIDAndBaseURL(t *testing.T) {
	_, mux := newRedirectAdapter(t, &fakeRepo{})

	cases := []struct {
		name   string
		method string
		target string
		body   string
		want   string
	}{
		{"store resolves relative redirect from BaseURL", http.MethodPost, "/admin/todos", `{"serial":"A"}`, "/admin/todos/1/edit"},
		{"store close prefers redirectClose", http.MethodPost, "/admin/todos?close=1", `{"serial":"A"}`, "/admin/todos/1"},
		{"update keeps an absolute redirect", http.MethodPut, "/admin/todos/7", `{"serial":"B"}`, "/absolute/7/check"},
		{"update close prefers redirectClose", http.MethodPut, "/admin/todos/7", `{"serial":"B","close":"1"}`, "/admin/todos/7/preview"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := sameOriginRequest(tc.method, tc.target, strings.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)

			if w.Code != http.StatusSeeOther {
				t.Fatalf("code %d, body %s", w.Code, w.Body.String())
			}
			loc := w.Header().Get("Location")
			if strings.Contains(loc, ":id") {
				t.Fatalf("redirect %q still contains the literal :id placeholder", loc)
			}
			if loc != tc.want {
				t.Fatalf("redirect = %q, want %q", loc, tc.want)
			}
		})
	}
}

// TestDefaultRedirectTemplate covers the resource-level fallback used when the
// form page declares no redirect of its own.
func TestDefaultRedirectTemplate(t *testing.T) {
	_, mux := newRedirectAdapter(t, &fakeRepo{})

	r := sameOriginRequest(http.MethodPost, "/admin/notes", strings.NewReader(`{"title":"N"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	if w.Code != http.StatusSeeOther {
		t.Fatalf("code %d, body %s", w.Code, w.Body.String())
	}
	if loc := w.Header().Get("Location"); loc != "/admin/notes/1" {
		t.Fatalf("defaultRedirect = %q, want /admin/notes/1", loc)
	}
}

// TestRedirectIDIsEscapedPerTargetPart pins that `:id` is escaped for the
// target part it lands in: url.PathEscape in path segments, url.QueryEscape in
// query values. An id containing `+`, `&`, `=`, a space or non-ASCII characters
// must survive the browser round-trip instead of corrupting the query.
func TestRedirectIDIsEscapedPerTargetPart(t *testing.T) {
	ids := []string{"a+b&c=d e", "юникод/ид", "100% #1?"}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			_, mux := newRedirectAdapter(t, &idRepo{id: id})

			r := sameOriginRequest(http.MethodPost, "/admin/items", strings.NewReader(`{"title":"X"}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)

			if w.Code != http.StatusSeeOther {
				t.Fatalf("code %d, body %s", w.Code, w.Body.String())
			}
			loc := w.Header().Get("Location")
			u, err := url.Parse(loc)
			if err != nil {
				t.Fatalf("parse %q: %v", loc, err)
			}
			if want := "/admin/items/" + id + "/edit"; u.Path != want {
				t.Fatalf("path = %q, want %q (location %q)", u.Path, want, loc)
			}
			if got, want := u.Query().Get("next"), "/items/"+id; got != want {
				t.Fatalf("next = %q, want %q (location %q)", got, want, loc)
			}
			if got := u.Query().Get("note"); got != id {
				t.Fatalf("note = %q, want %q (location %q)", got, id, loc)
			}
		})
	}
}
