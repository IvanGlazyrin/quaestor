// Package quaestor integrates the Quaestor admin panel into a Laravel for Go
// application as a first-class [laravel.Package].
//
// Install it by listing it in laravel.Options.Packages in bootstrap/app.go:
//
//	Packages: []laravel.Package{
//		quaestor.New(func(o *quaestor.Options) {
//			o.Authorize = func(ctx context.Context, key string) error {
//				return auth.Authorize(ctx, policies.Quaestor(key))
//			}
//		}),
//	},
//
// The package mounts the adapter's routes in the web group (so sessions,
// CSRF, authentication and flash are the application's own), serves the
// embedded UI through app.Assets, and bridges the host application's
// authenticated user to the adapter's permission checks.
package quaestor

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/routing"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

const (
	// DefaultBaseURL is the admin route prefix when neither Options nor the
	// environment sets one.
	DefaultBaseURL = "/admin"
	// DefaultResourceDir is where resource YAML files are read from when
	// neither Options nor the environment sets a directory.
	DefaultResourceDir = "admin/resources"
	// DefaultAssetNamespace is the app.Assets namespace the UI is served
	// under (at /vendor/<namespace>/).
	DefaultAssetNamespace = "quaestor"
	// DefaultUploadURL is the adapter's local upload URL, mounted beside the
	// admin routes so uploaded files are served.
	DefaultUploadURL = "/_quaestor/uploads"
)

// Package is the Quaestor admin panel as a laravel.Package. Build it with
// [New].
type Package struct {
	configure []func(*Options)
}

// New returns the package. Each configure function changes [Options] after
// the environment defaults are read, so code wins over QUAESTOR_* variables.
func New(configure ...func(*Options)) *Package {
	return &Package{configure: configure}
}

// Register mounts Quaestor in a Laravel for Go application. It implements
// [laravel.Package].
//
// Register may run more than once on the same Package value (Laravel collects
// package migrations before it builds the application), so it keeps no state
// on the Package: every call reads its settings and builds its routes anew.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := app.Config()
	env := app.Env()

	opts := Options{
		BaseURL:     envValue(env, "QUAESTOR_BASE_URL"),
		ResourceDir: envValue(env, "QUAESTOR_RESOURCE_DIR"),
	}
	for _, change := range p.configure {
		if change != nil {
			change(&opts)
		}
	}

	envName := firstNonEmpty(opts.Env, adapterEnv(opts.Adapter), appEnv(cfg), "production")
	dev := envName == "local" || envName == "development"

	base, err := normalizeBase(firstNonEmpty(opts.BaseURL, adapterBaseURL(opts.Adapter), DefaultBaseURL))
	if err != nil {
		return err
	}
	namespace := firstNonEmpty(opts.AssetNamespace, DefaultAssetNamespace)
	assetURL := strings.TrimRight(firstNonEmpty(opts.AssetURL, adapterAssetURL(opts.Adapter), "/vendor/"+namespace), "/")
	uploadURL := adapterUploadURL(opts.Adapter)
	resourceDir := resolveResourceDir(firstNonEmpty(opts.ResourceDir, adapterResourceDir(opts.Adapter), DefaultResourceDir), cfg)

	if err := checkMounts(base, assetURL, uploadURL); err != nil {
		return err
	}
	if named, ok := strings.CutPrefix(assetURL, "/vendor/"); ok && named != namespace {
		return fmt.Errorf("quaestor: AssetURL %s names the asset namespace %s, but AssetNamespace is %s: make them match, or set AssetURL to a path outside /vendor/", assetURL, named, namespace)
	}

	loader := laravelgo.NewSchemaLoader(resourceDir, dev)
	if err := loader.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("quaestor: reading resources from %s: %w", resourceDir, err)
	}

	ui, err := laravelgo.UIAssetsFS()
	if err != nil {
		return fmt.Errorf("quaestor: embedded UI assets: %w", err)
	}
	app.Assets(namespace, ui)

	build := func(pool *sql.DB, dialect laravelgo.Dialect) *laravelgo.Adapter {
		// Options.Dialect overrides what the connection reports; the
		// repository and the Builder must agree on one dialect.
		effective := dialect
		if opts.Dialect != "" {
			effective = opts.Dialect
		}
		var a laravelgo.Adapter
		if opts.Adapter != nil {
			a = *opts.Adapter
		} else {
			a = laravelgo.Adapter{
				Loader: loader,
				Repo:   laravelgo.NewSQLRepository(pool, effective),
				Env:    envName,
			}
			if dev {
				a.Introspector = laravelgo.NewSQLIntrospector(pool, effective)
			}
		}
		if a.Loader == nil {
			a.Loader = loader
		}
		// The package resolved these from Options, the environment, the
		// provided adapter and the defaults, in that order: assign the
		// winner so the mounted prefix and the adapter's own URLs agree.
		a.Env = envName
		a.BaseURL = base
		a.AssetURL = assetURL
		a.ResourceDir = resourceDir
		if opts.InertiaVersion != "" {
			a.InertiaVersion = opts.InertiaVersion
		}
		if a.Dialect == "" {
			a.Dialect = effective
		}
		if a.Perms == nil {
			a.Perms = permissionChecker(opts, dev)
		}
		if a.Permissions == nil && opts.Permissions != nil {
			granted := opts.Permissions
			a.Permissions = func(r *http.Request) []string { return granted(r.Context()) }
		}
		return &a
	}

	var handler http.Handler
	if opts.Adapter != nil {
		adapter := build(nil, "")
		if err := adapter.Validate(); err != nil {
			return fmt.Errorf("quaestor: %w", err)
		}
		handler = adapter.Handler()
	} else {
		handler = &dbHandler{
			build: func(pool *sql.DB, dialect laravelgo.Dialect) http.Handler {
				return build(pool, dialect).Handler()
			},
			byPool: map[*sql.DB]http.Handler{},
		}
	}

	adminHandler := flashStatus(handler)
	app.Web(func(route *routing.Router, _ *config.Config) {
		admin := route.Prefix(base).Without(inertia.Middleware{})
		if keys := flashKeys(opts); len(keys) > 0 {
			admin = admin.Middleware(flashBridge{keys: keys})
		}
		admin.Handle("/", adminHandler)
		admin.Handle("/{path...}", adminHandler)
	})

	if strings.HasPrefix(uploadURL, "/") {
		app.Web(func(route *routing.Router, _ *config.Config) {
			route.Without(inertia.Middleware{}).Handle(uploadURL+"/{file}", handler)
		})
	}
	if strings.HasPrefix(assetURL, "/") && assetURL != "/vendor/"+namespace {
		// A custom asset URL is served through the adapter's own asset route;
		// the default lives under /vendor/ and is served by app.Assets.
		app.Web(func(route *routing.Router, _ *config.Config) {
			route.Without(inertia.Middleware{}).Handle(assetURL+"/{path...}", handler)
		})
	}

	return nil
}

// normalizeBase returns the admin prefix with one leading and no trailing
// slash. The site root is refused: every other route would live under it.
func normalizeBase(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultBaseURL, nil
	}
	normalized := "/" + strings.Trim(trimmed, "/")
	if normalized == "/" {
		return "", errors.New("quaestor: BaseURL can't be the site root (\"\"), since the admin panel would answer every path: use a prefix such as /admin")
	}
	return normalized, nil
}

// checkMounts refuses route trees that would shadow each other. The adapter
// registers ServeMux patterns for its own asset and upload trees, which panic
// on registration when they overlap the admin subtree.
func checkMounts(base, assetURL, uploadURL string) error {
	local := func(u string) bool { return strings.HasPrefix(u, "/") }
	for _, tree := range []struct{ name, url string }{{"AssetURL", assetURL}, {"UploadURL", uploadURL}} {
		if !local(tree.url) {
			continue
		}
		if tree.url == base || strings.HasPrefix(tree.url, base+"/") {
			return fmt.Errorf("quaestor: %s %s is under BaseURL %s: ServeMux patterns would overlap; keep it outside the admin prefix", tree.name, tree.url, base)
		}
		if tree.url == "/" {
			return fmt.Errorf("quaestor: %s can't be the site root: give it its own path", tree.name)
		}
	}
	if local(assetURL) && local(uploadURL) &&
		(assetURL == uploadURL || strings.HasPrefix(assetURL, uploadURL+"/") || strings.HasPrefix(uploadURL, assetURL+"/")) {
		return fmt.Errorf("quaestor: AssetURL %s and UploadURL %s overlap: give each its own path", assetURL, uploadURL)
	}
	return nil
}

// resolveResourceDir resolves a relative resource directory against the
// application's base path, so a deployed binary finds its YAML next to its
// working files rather than in the process working directory.
func resolveResourceDir(dir string, cfg *config.Config) string {
	if dir == "" || filepath.IsAbs(dir) || cfg == nil || cfg.App.BasePath == "" {
		return dir
	}
	return filepath.Join(cfg.App.BasePath, dir)
}

func envValue(env *config.Env, key string) string {
	if env == nil {
		return ""
	}
	return env.String(key, "")
}

func appEnv(cfg *config.Config) string {
	if cfg == nil {
		return ""
	}
	return string(cfg.App.Env)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

func adapterBaseURL(a *laravelgo.Adapter) string {
	if a == nil {
		return ""
	}
	return a.BaseURL
}

func adapterAssetURL(a *laravelgo.Adapter) string {
	if a == nil {
		return ""
	}
	return a.AssetURL
}

func adapterUploadURL(a *laravelgo.Adapter) string {
	if a != nil && strings.TrimSpace(a.UploadURL) != "" {
		return strings.TrimRight(a.UploadURL, "/")
	}
	return DefaultUploadURL
}

func adapterResourceDir(a *laravelgo.Adapter) string {
	if a == nil {
		return ""
	}
	return a.ResourceDir
}

func adapterEnv(a *laravelgo.Adapter) string {
	if a == nil {
		return ""
	}
	return a.Env
}

var _ laravel.Package = (*Package)(nil)
