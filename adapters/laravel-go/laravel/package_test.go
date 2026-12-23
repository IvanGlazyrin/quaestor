package quaestor_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
	quaestor "github.com/IvanGlazyrin/quaestor/adapters/laravel-go/laravel"
)

func TestAdminRoutesMountInTheWebGroup(t *testing.T) {
	client := newApp(t)
	seedPosts(t, client)

	client.WithoutRedirects().Get("/admin").AssertRedirect("/admin/posts")
	client.Get("/admin/posts").AssertOK().
		AssertSee("Hello from Quaestor").
		AssertSee("ResourceIndex")
}

func TestEmbeddedUIAssetsAreServedByTheApplication(t *testing.T) {
	client := newApp(t)

	client.Get("/vendor/quaestor/style.css").AssertOK()
	client.Get("/vendor/quaestor/quaestor-ui.js").AssertOK()
}

func TestAssetNamespaceServesTheUIFromItsVendorPath(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.AssetNamespace = "custom" })

	client.Get("/vendor/custom/style.css").AssertOK()
}

func TestCustomAssetURLIsMountedThroughTheAdapter(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.AssetURL = "/static/quaestor" })

	client.Get("/static/quaestor/style.css").AssertOK()
}

// An absolute AssetURL (a CDN) is a documented configuration: the adapter must
// not register it as a local ServeMux pattern (registration panics on an
// unclean path) and must not leave its handler mutex locked when it does.
func TestAbsoluteAssetURLIsNotMountedLocally(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) {
		o.AssetURL = "https://cdn.example.com/assets"
	})
	seedPosts(t, client)

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Errorf("the request panicked: %v", recovered)
			}
		}()
		client.Get("/admin/posts").AssertOK().
			AssertSee("https://cdn.example.com/assets/quaestor-ui.js")
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the request hung: a bad asset pattern left the handler mutex locked")
	}
}

func TestBaseURLFromTheEnvironment(t *testing.T) {
	client := newAppEnv(t, map[string]string{
		"QUAESTOR_BASE_URL":     "/panel",
		"QUAESTOR_RESOURCE_DIR": resourceDir(t),
	})
	seedPosts(t, client)

	client.Get("/panel/posts").AssertOK()
	client.Get("/admin/posts").AssertNotFound()
}

func TestBaseURLWithoutALeadingSlashIsNormalized(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.BaseURL = "panel" })
	seedPosts(t, client)

	client.Get("/panel/posts").AssertOK()
}

func TestResourceDirFromTheEnvironment(t *testing.T) {
	client := newAppEnv(t, map[string]string{"QUAESTOR_RESOURCE_DIR": resourceDir(t)})
	seedPosts(t, client)

	client.Get("/admin/posts").AssertOK().AssertSee("Hello from Quaestor")
}

// A relative ResourceDir is resolved against the application's base path, not
// the process working directory.
func TestRelativeResourceDirResolvesAgainstTheAppBasePath(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "admin", "resources")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(resourceDir(t), "posts.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "posts.yaml"), source, 0o644); err != nil {
		t.Fatal(err)
	}

	client := newAppEnv(t, map[string]string{"APP_BASE_PATH": base}, func(o *quaestor.Options) {
		o.ResourceDir = "admin/resources"
	})
	seedPosts(t, client)

	client.Get("/admin/posts").AssertOK().AssertSee("Hello from Quaestor")
}

// The Builder generates SQL for the connection's dialect, not the Postgres
// fallback: SQLite runs on the adapter's MySQL-compatible path.
func TestBuilderUsesTheConnectionDialect(t *testing.T) {
	body := map[string]any{
		"changes": []any{map[string]any{
			"type": "add_column", "table": "posts",
			"column": map[string]any{"name": "title", "type": "text"},
		}},
	}
	migrationSQL := func(client *laraveltest.Client) string {
		res := client.WithHeader("Origin", "http://example.com").
			PostJSON("/admin/builder/migration", body).AssertOK()
		sql, _ := res.JSON[map[string]any]()["sql"].(string)
		return sql
	}

	fromConnection := newApp(t, func(o *quaestor.Options) { o.Env = "local" })
	if sql := migrationSQL(fromConnection); !strings.Contains(sql, "`posts`") {
		t.Fatalf("the Builder ignored the connection dialect: %q", sql)
	}

	overridden := newApp(t, func(o *quaestor.Options) {
		o.Env = "local"
		o.Dialect = laravelgo.DialectPostgres
	})
	if sql := migrationSQL(overridden); !strings.Contains(sql, `"posts"`) {
		t.Fatalf("Options.Dialect did not reach the Builder: %q", sql)
	}
}

func TestInertiaJSONCarriesTheAdapterVersion(t *testing.T) {
	client := newApp(t)
	seedPosts(t, client)

	client.WithHeader("X-Inertia", "true").Get("/admin/posts").AssertOK().
		AssertHeader("X-Inertia", "true").
		AssertHeader("X-Inertia-Version", "1").
		AssertSee(`"component":"ResourceIndex"`)
}

func TestInertiaVersionOption(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.InertiaVersion = "release-42" })
	seedPosts(t, client)

	client.WithHeader("X-Inertia", "true").Get("/admin/posts").AssertOK().
		AssertHeader("X-Inertia-Version", "release-42")
}

func TestStaleInertiaVersionIsAConflict(t *testing.T) {
	client := newApp(t)

	client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "stale").
		Get("/admin/posts?page=2").
		AssertConflict().
		AssertHeader("X-Inertia-Version", "1").
		AssertHeaderContains("X-Inertia-Location", "/admin/posts?page=2")
}

func TestLaravelInertiaMiddlewareIsExcludedFromAdminRoutes(t *testing.T) {
	client := newAppWith(t, laravel.Options{
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{
				Version: func(*web.Request) string { return "laravel-version" },
			})
		},
	})
	seedPosts(t, client)

	// The adapter's version is 1. Laravel's middleware would answer 409 for a
	// client on version 1; the package removes it from the admin routes.
	client.WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "1").
		Get("/admin/posts").AssertOK().AssertHeader("X-Inertia-Version", "1")
}

func TestBaseURLOption(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.BaseURL = "/panel" })
	seedPosts(t, client)

	client.Get("/panel/posts").AssertOK()
	client.Get("/admin/posts").AssertNotFound()
}

func TestRootBaseURLStopsStartup(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config: laraveltest.Config(),
		Packages: []laravel.Package{quaestor.New(func(o *quaestor.Options) {
			o.BaseURL = "/"
			o.ResourceDir = resourceDir(t)
		})},
	})
	if err == nil || !strings.Contains(err.Error(), "site root") {
		t.Fatalf("laravel.New returned %v, want an error about the site root", err)
	}
}

func TestUploadsAreStoredAndServedFromTheMountedTree(t *testing.T) {
	client := newApp(t, func(o *quaestor.Options) { o.Perms = allowAll })
	seedPosts(t, client)

	res := client.
		WithHeader("Origin", "http://example.com").
		WithHeader("Sec-Fetch-Site", "same-origin").
		Upload("/admin/upload?resource=posts", nil, webtest.FakeFile("file", "note.txt", 1)).
		AssertOK()

	body := res.JSON[map[string]any]()
	url, _ := body["url"].(string)
	if url == "" {
		t.Fatalf("the upload response has no url: %v", body)
	}
	client.Get(url).AssertOK()
}

func TestProvidedAdapterIsMountedAsIs(t *testing.T) {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	pool := conn.Pool()
	if _, err := conn.Exec(context.Background(), `CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT)`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(context.Background(), `INSERT INTO posts (title) VALUES ('From the provided adapter')`); err != nil {
		t.Fatal(err)
	}

	loader := laravelgo.NewSchemaLoader(resourceDir(t), false)
	if err := loader.Load(); err != nil {
		t.Fatal(err)
	}
	adapter := &laravelgo.Adapter{
		Loader:  loader,
		Repo:    laravelgo.NewSQLRepository(pool, laravelgo.DialectMySQL),
		Env:     "testing",
		BaseURL: "/old-prefix",
		Perms:   allowAll,
	}
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{quaestor.New(func(o *quaestor.Options) {
			o.Adapter = adapter
			o.BaseURL = "/panel"
		})},
	})

	// Options.BaseURL wins over the provided adapter's prefix, so the mount
	// and the adapter's generated URLs agree.
	client.Get("/panel/posts").AssertOK().AssertSee("From the provided adapter")
	client.Get("/old-prefix/posts").AssertNotFound()
}

func TestRegisterRunsAgainForMigrations(t *testing.T) {
	pkg := quaestor.New(func(o *quaestor.Options) {
		o.ResourceDir = resourceDir(t)
		o.Perms = allowAll
	})
	cfg := laraveltest.Config()
	cfg.App.BasePath = t.TempDir()
	cfg.Database.URL = "sqlite:database.sqlite"
	options := laravel.Options{
		Config:   cfg,
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{pkg},
	}

	if _, err := laravel.Migrations(options); err != nil {
		t.Fatalf("Migrations: %v", err)
	}

	client := laraveltest.New(t, options)
	seedPosts(t, client)
	client.Get("/admin/posts").AssertOK()
}
