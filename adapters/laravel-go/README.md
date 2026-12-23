# laravel-go adapter

The reference Quaestor adapter. It embeds the prebuilt React admin UI and serves
the whole panel - Inertia pages, CRUD, relations, uploads and the dev Builder -
from a single `http.Handler` that speaks the
[`spec/inertia-contract.ts`](../../spec/inertia-contract.ts) props contract.

Module: `github.com/IvanGlazyrin/quaestor/adapters/laravel-go` (Go 1.27).
User documentation: [docs-site/adapters-go.md](../../docs-site/adapters-go.md).

## Quick start

```go
package main

import (
	"database/sql"
	"log"
	"net/http"

	laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

func main() {
	db, _ := sql.Open("postgres", dsn)
	loader := laravelgo.NewSchemaLoader("admin/resources", true /* dev hot reload */)
	if err := loader.Load(); err != nil {
		log.Fatal(err)
	}

	adapter := &laravelgo.Adapter{
		Loader: loader,
		Repo:   laravelgo.NewSQLRepository(db, laravelgo.DialectPostgres),
		Perms:  myPermissionChecker, // required outside local/development
		Env:    "local",
	}

	mux := http.NewServeMux()
	adapter.RegisterRoutes(mux)
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

`Adapter.Validate()` is called by `RegisterRoutes`/`Handler`; a nil `Loader`,
`Repo` or (outside local/development) `Perms` panics with an explicit message
instead of serving empty pages.

## Mounting

A `ServeMux` pattern without a trailing wildcard matches only the exact path, so
`mux.Handle("/admin", adapter.Handler())` never sees `/admin/todos`. Mount the
subtree and the asset/upload trees separately (they live outside `BaseURL`):

```go
h := adapter.Handler()
mux.Handle("/admin", h)              // bare base URL
mux.Handle("/admin/", h)             // admin pages
mux.Handle("/_quaestor/assets/", h)  // embedded UI bundle
mux.Handle("/_quaestor/uploads/", h) // local UploadURL (the default)
```

The upload tree is mounted whenever `UploadURL` is a local path (the default);
`UploadDir` defaults to a temp directory.

In Laravel Go:

```go
route.Handle("/admin", adapter.Handler())
route.Handle("/admin/{path...}", adapter.Handler())
route.Handle("/_quaestor/assets/{path...}", adapter.Handler())
route.Handle("/_quaestor/uploads/{path...}", adapter.Handler())
```

The [`laravel` submodule](#laravel-go-package) does these mounts (and more) for
you when you install it as a `laravel.Package`.

Keep `AssetURL` / `UploadURL` outside `BaseURL`. Moving them under `/admin`
overlaps the `/admin/{resource}/{action}` patterns and `ServeMux` panics at
registration.

## Inertia

- Only `X-Inertia: true` marks a request as Inertia; plain XHRs still get the
  HTML shell. Responses carry `Vary: X-Inertia`.
- Partial reloads honor `X-Inertia-Partial-Component` (must match the page),
  `X-Inertia-Partial-Data`, `X-Inertia-Partial-Except` and `X-Inertia-Reset`.
- `Adapter.InertiaVersion` (default `"1"`) is the asset version. A GET with a
  different `X-Inertia-Version` gets `409` + `X-Inertia-Location`, which reloads
  the page. Bump it when the embedded bundle changes.
- Redirecting an Inertia request to another host or scheme returns `409` +
  `X-Inertia-Location` instead of `303 Location`.

**Do not stack two Inertia stacks.** Laravel Go ships its own
`inertia.Middleware`. Wrapping the Quaestor handler with it (or mounting
Quaestor inside a group that already runs it) makes both stacks disagree about
the asset version: each `409` sends the client to the other stack's version and
the page reloads forever. Mount Quaestor outside that middleware group, or set
`Adapter.InertiaVersion` to the middleware's version and keep exactly one source
of shared props and root view.

## Laravel Go package

`laravel/` is a nested module (`github.com/IvanGlazyrin/quaestor/adapters/laravel-go/laravel`,
package `quaestor`) that installs the adapter as a first-class `laravel.Package`:

```go
Packages: []laravel.Package{
	quaestor.New(func(o *quaestor.Options) {
		o.Authorize = func(ctx context.Context, key string) error {
			return auth.Authorize(ctx, policies.Quaestor(key))
		}
	}),
},
```

It mounts the admin routes in the web group (excluding Laravel's
`inertia.Middleware` on purpose), serves the UI with
`app.Assets("quaestor", fs)` at `/vendor/quaestor/`, and bridges Laravel's
authenticated user to the adapter's permission checks. The full option list and
the CSRF/Inertia/Perms/flash caveats are in
[docs-site/adapters-go.md](../../docs-site/adapters-go.md#laravel-go-package).

## CSRF and the same-origin guard

State-changing routes are wrapped in `RequireSameOrigin` by default: it rejects
requests whose `Origin` (or `Referer`) is missing or names another host. It is a
supplement, not a replacement, for token CSRF:

- With Laravel's `ValidateCSRFToken` already in the stack, keep both - the
  Inertia/axios client sends the token and the browser sends `Origin`, so
  legitimate requests pass both checks.
- `DisableSameOrigin: true` is only for non-browser clients that cannot send
  `Origin`/`Referer`; do not disable CSRF to make the guard pass.
- Behind a proxy that rewrites `Host`, preserve the public host or the guard
  rejects legitimate requests.

## Auth and permissions

The adapter does not authenticate users. Mount it behind the host app's auth
middleware. Authorization is layered: `Adapter.Perms` checks per-resource keys
(`view`/`manage` plus October `model*` keys), `Adapter.Permissions` exposes the
granted keys to the UI so per-item controls hide, and `Adapter.UploadPermission`
guards upload writes.

## Main fields

| Field                                 | Default                         | Purpose                                  |
| ------------------------------------- | ------------------------------- | ---------------------------------------- |
| `Loader` / `Repo`                     | required                        | schema source and data access            |
| `Perms`                               | allow all in local/dev          | permission checker                       |
| `BaseURL`                             | `/admin`                        | admin route prefix                       |
| `AssetURL`                            | `/_quaestor/assets`             | embedded UI asset base                   |
| `InertiaVersion`                      | `"1"`                           | Inertia asset version                    |
| `UploadDir` / `UploadURL`             | temp dir / `/_quaestor/uploads` | upload storage and serve base            |
| `UploadPermission` / `MaxUploadBytes` | - / 16 MB                       | upload guard and size limit              |
| `Env`                                 | -                               | `local`/`development` mounts the Builder |
| `DisableSameOrigin`                   | `false`                         | opt out of the Origin/Referer guard      |
| `Locale` / `Translations`             | -                               | UI locale (default `ru`) and overrides   |
| `NavigationConfig` / `Branding`       | -                               | navigation layout and branding           |
| `Navigation` / `NavigationFunc`       | -                               | curated or per-request navigation tree   |
| `Permissions`                         | -                               | granted permission keys for the UI       |
| `Logger`                              | `slog.Default()`                | operational errors and dev warnings      |
| `Introspector` / `ResourceDir`        | - / `admin/resources`           | Builder database tab and YAML output     |

See [Configuration](../../docs-site/configuration.md) for every field.

## Tests

From this directory:

```bash
go test ./...
go vet ./...
gofmt -l .
```
