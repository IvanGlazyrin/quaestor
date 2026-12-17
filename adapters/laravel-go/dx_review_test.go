package laravelgo

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const dxTodosYAML = `
resource: todos
table: todos
label: Todos
list:
  columns:
    - { name: id, type: number }
  exportable: true
form:
  fields:
    title: { type: text }
`

// captureLogger returns a logger writing text records into the buffer.
func captureLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func writeDXResource(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newDXAdapter(t *testing.T, repo Repository, env string, logger *slog.Logger) *Adapter {
	t.Helper()
	dir := t.TempDir()
	writeDXResource(t, dir, "todos.yaml", dxTodosYAML)
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	return &Adapter{
		Loader: loader, Repo: repo, Hooks: NewHooks(),
		BaseURL: "/admin", Env: env, Logger: logger,
		// Production adapters must wire a checker; these tests exercise other
		// behaviour, so grant everything.
		Perms: func(*http.Request, string) bool { return true },
	}
}

func TestRegisterRoutesPanicsOnMissingLoader(t *testing.T) {
	logger, buf := captureLogger()
	a := &Adapter{Repo: &fakeRepo{}, Logger: logger}
	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("RegisterRoutes with nil Loader must panic")
		}
		if !strings.Contains(rec.(string), "Loader") {
			t.Fatalf("panic message should name Loader: %v", rec)
		}
		if !strings.Contains(buf.String(), "invalid adapter configuration") {
			t.Fatalf("misconfiguration not logged: %s", buf.String())
		}
	}()
	a.RegisterRoutes(http.NewServeMux())
}

func TestRegisterRoutesPanicsOnMissingRepo(t *testing.T) {
	logger, _ := captureLogger()
	dir := t.TempDir()
	writeDXResource(t, dir, "todos.yaml", dxTodosYAML)
	loader := NewSchemaLoader(dir, false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	a := &Adapter{Loader: loader, Logger: logger}
	defer func() {
		rec := recover()
		if rec == nil {
			t.Fatal("RegisterRoutes with nil Repo must panic")
		}
		if !strings.Contains(rec.(string), "Repo") {
			t.Fatalf("panic message should name Repo: %v", rec)
		}
	}()
	a.RegisterRoutes(http.NewServeMux())
}

func TestHookForUnknownResourceWarnsOnceInDevOnly(t *testing.T) {
	for _, env := range []string{"local", "production"} {
		t.Run(env, func(t *testing.T) {
			logger, buf := captureLogger()
			a := newDXAdapter(t, &fakeRepo{}, env, logger)
			a.Hooks.ExtendForm("todo", func(*FormSchema) {}) // typo: todos

			mux := http.NewServeMux()
			a.RegisterRoutes(mux)
			// A request runs the same check again; the warning must not repeat.
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", "/admin/todos", nil))

			got := strings.Contains(buf.String(), "hook registered for unknown resource")
			if env == "local" && !got {
				t.Fatalf("expected a warning for the misspelled hook target: %s", buf.String())
			}
			if env == "production" && got {
				t.Fatalf("production must not warn: %s", buf.String())
			}
			if strings.Count(buf.String(), "hook registered for unknown resource") > 1 {
				t.Fatalf("warning repeated: %s", buf.String())
			}
		})
	}
}

func TestUnknownSchemaKeysWarnOnceInDevOnly(t *testing.T) {
	const yamlDoc = `
resource: todos
table: todos
label: Todos
lst: {}
list:
  columns:
    - { name: id, type: number, sortabel: true }
form:
  fields:
    title: { type: text, lbl: Title }
`
	for _, dev := range []bool{true, false} {
		t.Run(strings.Join([]string{"dev", map[bool]string{true: "on", false: "off"}[dev]}, "="), func(t *testing.T) {
			dir := t.TempDir()
			writeDXResource(t, dir, "todos.yaml", yamlDoc)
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
			for _, key := range []string{"lst", "list.columns[0].sortabel", "form.fields.title.lbl"} {
				if !strings.Contains(out, key) {
					t.Fatalf("missing warning for %q in: %s", key, out)
				}
			}
			// A hot reload re-reads the same file: warn once, not per load.
			buf.Reset()
			if err := loader.Load(); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(buf.String(), "unknown resource schema key") {
				t.Fatalf("unknown keys warned again on reload: %s", buf.String())
			}
		})
	}
}

func TestUnknownSchemaKeysAllowsDynamicMapKeys(t *testing.T) {
	dir := t.TempDir()
	writeDXResource(t, dir, "todos.yaml", `
resource: todos
table: todos
label: Todos
form:
  fields:
    any_field_name: { type: text }
    nested: { type: repeater, form: { child_field: { type: text } } }
`)
	logger, buf := captureLogger()
	loader := NewSchemaLoader(dir, true)
	loader.Logger = logger
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "unknown resource schema key") {
		t.Fatalf("user-defined field names reported as unknown: %s", buf.String())
	}
}

func TestSchemaLoaderReloadFailureIsLogged(t *testing.T) {
	logger, buf := captureLogger()
	loader := NewSchemaLoader(filepath.Join(t.TempDir(), "missing"), true)
	loader.Logger = logger
	_ = loader.Resources() // ensure() reload fails best-effort
	if !strings.Contains(buf.String(), "reload failed") {
		t.Fatalf("reload failure not logged: %s", buf.String())
	}
}

func TestFailDetailOnlyInDev(t *testing.T) {
	const secret = "SELECT * FROM secret_table: boom"
	for _, env := range []string{"local", "development", "production"} {
		t.Run(env, func(t *testing.T) {
			logger, buf := captureLogger()
			a := &Adapter{Env: env, Logger: logger}
			w := httptest.NewRecorder()
			a.fail(w, httptest.NewRequest("GET", "/admin/todos", nil), http.StatusInternalServerError, "list error", errors.New(secret))

			if w.Code != http.StatusInternalServerError {
				t.Fatalf("code %d", w.Code)
			}
			dev := env == "local" || env == "development"
			if exposed := strings.Contains(w.Body.String(), "secret_table"); exposed != dev {
				t.Fatalf("env %s: detail exposed=%v, want %v (body %q)", env, exposed, dev, w.Body.String())
			}
			if !strings.Contains(buf.String(), "secret_table") {
				t.Fatalf("underlying error not logged: %s", buf.String())
			}
		})
	}
}

// failingRepo overrides fakeRepo methods with injected errors.
type failingRepo struct {
	*fakeRepo
	listErr   error
	findErr   error
	createErr error
	deleteErr error
}

func (f *failingRepo) Find(ctx context.Context, res *Resource, id string) (map[string]any, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	return f.fakeRepo.Find(ctx, res, id)
}

func (f *failingRepo) List(ctx context.Context, res *Resource, q ListQuery) ([]map[string]any, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.fakeRepo.List(ctx, res, q)
}

func (f *failingRepo) Create(ctx context.Context, res *Resource, data map[string]any) (any, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	return f.fakeRepo.Create(ctx, res, data)
}

func (f *failingRepo) Delete(ctx context.Context, res *Resource, id string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	return f.fakeRepo.Delete(ctx, res, id)
}

func TestEditAndPreviewFindErrors(t *testing.T) {
	const secret = "SELECT * FROM secret_table: boom"
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"generic error is 500", errors.New(secret), http.StatusInternalServerError},
		{"record not found is 404", ErrRecordNotFound, http.StatusNotFound},
		{"raw sql no rows is 404", sql.ErrNoRows, http.StatusNotFound},
	}
	for _, env := range []string{"local", "production"} {
		for _, tc := range cases {
			for _, action := range []string{"edit", "preview"} {
				t.Run(env+"/"+action+"/"+tc.name, func(t *testing.T) {
					logger, buf := captureLogger()
					repo := &failingRepo{fakeRepo: &fakeRepo{}, findErr: tc.err}
					a := newDXAdapter(t, repo, env, logger)
					mux := http.NewServeMux()
					a.RegisterRoutes(mux)

					w := httptest.NewRecorder()
					mux.ServeHTTP(w, httptest.NewRequest("GET", "/admin/todos/1/"+action, nil))

					if w.Code != tc.want {
						t.Fatalf("code %d, want %d (body %s)", w.Code, tc.want, w.Body.String())
					}
					if tc.want == http.StatusInternalServerError {
						exposed := strings.Contains(w.Body.String(), "secret_table")
						if env == "local" && !exposed {
							t.Fatalf("dev response hides the error: %s", w.Body.String())
						}
						if env == "production" && exposed {
							t.Fatalf("production response leaks the error: %s", w.Body.String())
						}
						if !strings.Contains(buf.String(), "secret_table") {
							t.Fatalf("underlying error not logged: %s", buf.String())
						}
					}
				})
			}
		}
	}
}

func TestHandlerErrorsAreWiredToFail(t *testing.T) {
	const secret = "SELECT * FROM secret_table: boom"
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		repo   *failingRepo
	}{
		{"list", "GET", "/admin/todos", "", &failingRepo{fakeRepo: &fakeRepo{}, listErr: errors.New(secret)}},
		{"create", "POST", "/admin/todos", `{"title":"x"}`, &failingRepo{fakeRepo: &fakeRepo{}, createErr: errors.New(secret)}},
		{"delete", "DELETE", "/admin/todos/1", "", &failingRepo{fakeRepo: &fakeRepo{}, deleteErr: errors.New(secret)}},
		{"export", "GET", "/admin/todos/export", "", &failingRepo{fakeRepo: &fakeRepo{}, listErr: errors.New(secret)}},
	}
	for _, env := range []string{"local", "production"} {
		for _, tc := range cases {
			t.Run(env+"/"+tc.name, func(t *testing.T) {
				logger, buf := captureLogger()
				a := newDXAdapter(t, tc.repo, env, logger)
				mux := http.NewServeMux()
				a.RegisterRoutes(mux)

				r := sameOriginRequest(tc.method, tc.path, strings.NewReader(tc.body))
				if tc.body != "" {
					r.Header.Set("Content-Type", "application/json")
				}
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, r)

				if w.Code != http.StatusInternalServerError {
					t.Fatalf("code %d, body %s", w.Code, w.Body.String())
				}
				exposed := strings.Contains(w.Body.String(), "secret_table")
				if env == "local" && !exposed {
					t.Fatalf("dev response hides the error: %s", w.Body.String())
				}
				if env == "production" && exposed {
					t.Fatalf("production response leaks the error: %s", w.Body.String())
				}
				if !strings.Contains(buf.String(), "secret_table") {
					t.Fatalf("underlying error not logged: %s", buf.String())
				}
			})
		}
	}
}
