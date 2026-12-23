package quaestor_test

import (
	"net/http"
	"path/filepath"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	quaestor "github.com/IvanGlazyrin/quaestor/adapters/laravel-go/laravel"
)

// testUser is the host application's user type: only what auth needs.
type testUser struct {
	ID int
}

func (u testUser) AuthIdentifier() string    { return strconv.Itoa(u.ID) }
func (u testUser) AuthPassword() string      { return "" }
func (u testUser) AuthRememberToken() string { return "" }

// allowAll permits every Quaestor permission key.
func allowAll(*http.Request, string) bool { return true }

// resourceDir is the absolute testdata directory. Tests run in this package's
// directory, but the application's base path is a temp dir.
func resourceDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", "resources"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// newApp boots a Laravel for Go application with Quaestor installed, backed by
// a file-based SQLite database in the test's temp dir (a file, so the test and
// the requests share it across pool connections).
func newApp(t *testing.T, configure ...func(*quaestor.Options)) *laraveltest.Client {
	t.Helper()
	return newAppWith(t, laravel.Options{}, configure...)
}

// newAppWith is newApp with extra Laravel options, such as app middleware.
func newAppWith(t *testing.T, options laravel.Options, configure ...func(*quaestor.Options)) *laraveltest.Client {
	t.Helper()
	configure = append([]func(*quaestor.Options){
		func(o *quaestor.Options) {
			o.ResourceDir = resourceDir(t)
			o.Perms = allowAll
		},
	}, configure...)
	options.Drivers = append([]db.Driver{sqlite.Driver}, options.Drivers...)
	options.Packages = append([]laravel.Package{quaestor.New(configure...)}, options.Packages...)
	webRoutes := options.Routes.Web
	options.Routes.Web = func(route *routing.Router, cfg *config.Config) {
		route.Get("/flash", func(r *web.Request) *web.Response {
			r.Session().Flash("status", "Saved!")
			return web.Redirect("/admin")
		})
		if webRoutes != nil {
			webRoutes(route, cfg)
		}
	}
	return laraveltest.New(t, options,
		laraveltest.Env(map[string]string{
			"APP_BASE_PATH": t.TempDir(),
			"DATABASE_URL":  "sqlite:database.sqlite",
		}),
	)
}

// seedPosts creates the table the posts resource manages and one row.
func seedPosts(t *testing.T, client *laraveltest.Client) {
	t.Helper()
	ctx := client.Context()
	for _, statement := range []string{
		`CREATE TABLE posts (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT)`,
		`INSERT INTO posts (title) VALUES ('Hello from Quaestor')`,
	} {
		if _, err := db.From(ctx).Exec(ctx, statement); err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
	}
}
