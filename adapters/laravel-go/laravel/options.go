package quaestor

import (
	"context"
	"net/http"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

// Options configures the Quaestor package. Read the environment first
// (QUAESTOR_BASE_URL, QUAESTOR_RESOURCE_DIR) and then apply the configure
// functions passed to [New], so code wins over the environment.
//
// The zero Options mounts Quaestor at /admin with resources from
// admin/resources, serves the UI at /vendor/quaestor/, uses the application's
// database connection and denies permission checks to guests.
type Options struct {
	// Adapter is a pre-built Quaestor adapter. When nil, the package builds
	// one per database pool from the application's connection
	// (db.From(ctx).Pool()) and ResourceDir, so the panel reads the same
	// database as the rest of the application.
	//
	// A provided adapter keeps its own Loader, Repo, Hooks, upload settings
	// and so on; the package only fills fields that are empty (BaseURL,
	// AssetURL, Env, Perms, Permissions, InertiaVersion, Dialect,
	// ResourceDir).
	Adapter *laravelgo.Adapter

	// BaseURL is the route prefix of the admin panel. QUAESTOR_BASE_URL sets
	// it; the default is /admin (or the provided Adapter's BaseURL).
	BaseURL string

	// ResourceDir is the directory of resource YAML files, resolved against
	// the application's base path when relative. QUAESTOR_RESOURCE_DIR sets
	// it; the default is admin/resources (or the provided Adapter's
	// ResourceDir).
	ResourceDir string

	// Env is the environment name the adapter sees: local and development
	// serve the Builder and allow every permission when no bridge is set.
	// The default is the Adapter's Env, then APP_ENV.
	Env string

	// InertiaVersion is the asset version in the adapter's Inertia pages.
	// Bump it when the embedded UI bundle changes: a client on another version
	// gets one 409 and reloads the page. Default: the Adapter's version, else
	// the adapter's own default ("1").
	InertiaVersion string

	// AssetNamespace is the app.Assets namespace for the embedded UI,
	// served at /vendor/<namespace>/. Default: quaestor.
	AssetNamespace string

	// AssetURL overrides the public base URL of the UI assets. Set it when
	// the assets are served from a CDN or another path; it must stay
	// outside BaseURL. Default: /vendor/<AssetNamespace> (or the Adapter's
	// AssetURL).
	AssetURL string

	// Dialect overrides the SQL dialect used when the package builds the
	// adapter from the application's database: the repository and the
	// Builder both use it. By default it follows the application's
	// connection (PostgreSQL, MySQL, MariaDB; SQLite uses the adapter's
	// MySQL-compatible path).
	Dialect laravelgo.Dialect

	// Perms checks one Quaestor permission key for a request. It has the
	// final word over Authorize, and receives the request context, which
	// carries the Laravel auth guard, so it may call auth.User, auth.Can or
	// r.User itself:
	//
	//	Perms: func(r *http.Request, key string) bool {
	//		user := auth.User[models.User](r.Context())
	//		return user != nil && user.Can(key)
	//	},
	Perms func(r *http.Request, key string) bool

	// Authorize checks one Quaestor permission key through the application's
	// policies. Return nil to allow, a *auth.Denial (auth.Allow/auth.Deny)
	// to deny, or another error to deny and report:
	//
	//	Authorize: func(ctx context.Context, key string) error {
	//		return auth.Authorize(ctx, policies.Quaestor(key))
	//	},
	//
	// Without Perms or Authorize, local/development allows everything (as
	// the adapter does) and every other environment allows authenticated
	// users only: mount the panel behind auth.Session and add an Authorize
	// for real authorization.
	Authorize func(ctx context.Context, key string) error

	// Permissions returns the permission keys granted to the current user,
	// which the UI uses to hide per-item controls it cannot use.
	Permissions func(ctx context.Context) []string

	// FlashKeys are session keys carried into Quaestor pages as flash data
	// (the UI's toast/banner). The default is ["status"], the key Laravel
	// shares after a redirect; "status" reaches the UI as "success", while
	// other keys keep their name (the layout shows success, error, warning
	// and info). A message survives redirects and non-page answers (JSON
	// mutations, Inertia 409s) and is bound to the session that produced it.
	// Flash data set with laravelgo.SetFlash on the adapter itself works
	// without this bridge. Pass an empty, non-nil slice to disable it.
	FlashKeys []string
}
