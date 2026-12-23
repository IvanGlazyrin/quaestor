package quaestor_test

import (
	"encoding/json"
	"maps"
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
	"go.laravel.com/webtest"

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

// newAppEnv is newApp with extra environment variables, merged over the test
// defaults (APP_BASE_PATH, DATABASE_URL): keys in env win.
func newAppEnv(t *testing.T, env map[string]string, configure ...func(*quaestor.Options)) *laraveltest.Client {
	t.Helper()
	return newAppWithEnv(t, laravel.Options{}, env, configure...)
}

// newAppWith is newApp with extra Laravel options, such as app middleware.
func newAppWith(t *testing.T, options laravel.Options, configure ...func(*quaestor.Options)) *laraveltest.Client {
	t.Helper()
	return newAppWithEnv(t, options, nil, configure...)
}

// newAppWithEnv is newAppWith with extra environment variables.
func newAppWithEnv(t *testing.T, options laravel.Options, env map[string]string, configure ...func(*quaestor.Options)) *laraveltest.Client {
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
	vars := map[string]string{
		"APP_BASE_PATH": t.TempDir(),
		"DATABASE_URL":  "sqlite:database.sqlite",
	}
	maps.Copy(vars, env)
	return laraveltest.New(t, options, laraveltest.Env(vars))
}

// pageProps decodes the props of an Inertia JSON page response.
func pageProps(t *testing.T, res *webtest.Response) map[string]any {
	t.Helper()
	var page struct {
		Props map[string]any `json:"props"`
	}
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil {
		t.Fatalf("the response is not an Inertia JSON page: %v\n%s", err, res.Body)
	}
	return page.Props
}

// flashProps returns the page's flash prop as a map, or nil when the page has
// none.
func flashProps(t *testing.T, res *webtest.Response) map[string]any {
	t.Helper()
	flash, _ := pageProps(t, res)["flash"].(map[string]any)
	return flash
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
