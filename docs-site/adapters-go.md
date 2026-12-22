---
title: Go adapter
keywords: Go admin panel, go.laravel.com, Inertia.js Go, SQL whitelist
description: The Go adapter for Quaestor - Adapter fields, routes, repository
  interfaces, extension hooks, schema loading and packaging.
---

# Go adapter

`adapters/laravel-go` - the reference implementation
(`github.com/IvanGlazyrin/quaestor/adapters/laravel-go`, Go 1.27). It embeds the
prebuilt UI and serves the whole admin panel.

## Adapter fields

Every `Adapter` field (`Loader`, `Repo`, `Hooks`, `Perms`, `Dialect`,
`BaseURL`, `AssetURL`, `InertiaVersion`, uploads, `Navigation` / `NavigationFunc`,
`NavigationConfig`, `Branding`, `Permissions`, `Locale` / `Translations`,
`Env`, `Logger`, `Introspector`, `ResourceDir`) is documented with its default
on the [Configuration](/configuration) page, except `InertiaVersion` which is
described under [Inertia integration](#inertia-integration).

## Routing

```go
mux := http.NewServeMux()
adapter.RegisterRoutes(mux)   // mount everything on your own mux
```

`Adapter.Handler()` returns the same routes already wired on a fresh mux, ready
to mount in another router. A pattern without a trailing wildcard covers only
the exact path: `http.Handle("/admin", adapter.Handler())` serves `/admin` and
nothing below it, so `/admin/todos` never reaches the adapter. Mount the whole
subtree, and mount the asset/upload trees separately because they live outside
`BaseURL` by default:

```go
h := adapter.Handler()
mux.Handle("/admin", h)              // bare base URL (redirects to a resource)
mux.Handle("/admin/", h)             // every admin page
mux.Handle("/_quaestor/assets/", h)  // embedded UI bundle
mux.Handle("/_quaestor/uploads/", h) // local UploadURL (the default)
```

In Laravel Go the equivalent mounts are:

```go
route.Handle("/admin", adapter.Handler())
route.Handle("/admin/{path...}", adapter.Handler())
route.Handle("/_quaestor/assets/{path...}", adapter.Handler())
route.Handle("/_quaestor/uploads/{path...}", adapter.Handler()) // local UploadURL (the default)
```

The upload tree is mounted whenever `UploadURL` is a local path (the default
`/_quaestor/uploads`); `UploadDir` defaults to a temp directory and does not
need to be set for uploads to be stored and served.

Keep `AssetURL` and `UploadURL` outside `BaseURL` (the defaults do). Moving
them under `/admin` makes their `ServeMux` subtree overlap
`/admin/{resource}/{action}` patterns and registration panics with a pattern
conflict (pinned by `TestAssetURLUnderBaseURLConflicts`). An absolute
`UploadURL` (CDN) is not registered locally at all.

| Method       | Path                                            |
| ------------ | ----------------------------------------------- |
| GET          | `/admin` (redirects to the first resource)      |
| GET          | `/admin/{resource}`                             |
| GET          | `/admin/{resource}/create`                      |
| GET          | `/admin/{resource}/{id}/edit`                   |
| GET          | `/admin/{resource}/{id}/preview`                |
| POST         | `/admin/{resource}`                             |
| PUT / PATCH  | `/admin/{resource}/{id}`                        |
| DELETE       | `/admin/{resource}/{id}`                        |
| POST         | `/admin/{resource}/bulk-delete`                 |
| GET          | `/admin/{resource}/export`                      |
| POST         | `/admin/{resource}/import`                      |
| GET / POST   | `/admin/{resource}/{id}/{relation}`             |
| PUT / DELETE | `/admin/{resource}/{id}/{relation}/{relatedId}` |
| POST         | `/admin/{resource}/{id}/actions/{handler}`      |
| POST         | `/admin/upload`                                 |
| GET          | `/_quaestor/uploads/{file}`                     |
| GET          | `/_quaestor/assets/*`                           |
| GET          | `/admin/builder` (dev only)                     |

## Inertia integration

The adapter implements the Inertia protocol subset the embedded UI needs (see
[the protocol](https://inertiajs.com/the-protocol)):

- `IsInertia` trusts only `X-Inertia: true`. `X-Requested-With: XMLHttpRequest`
  is sent by every XHR and does not turn a page route into JSON.
- Every page and redirect response carries `Vary: X-Inertia` (the same URL
  serves HTML or JSON); Inertia responses also carry `X-Inertia: true` and
  `X-Inertia-Version`.
- Partial reloads are filtered only when `X-Inertia-Partial-Component` equals
  the rendered component. `X-Inertia-Partial-Data` keeps the listed props,
  `X-Inertia-Partial-Except` drops them (`except` wins over `data`), and
  `X-Inertia-Reset` props are always included so the client gets a fresh value.
- `Adapter.InertiaVersion` (default `"1"`) is the asset version in the page
  object. A GET Inertia request that sends a different `X-Inertia-Version`
  receives `409 Conflict` + `X-Inertia-Location` (the full current URL, built
  from `X-Forwarded-Host`/`X-Forwarded-Proto` when a proxy sets them), and
  the client performs a full page visit. Requests without the header are
  served. Bump the version whenever the embedded bundle changes.
- Redirecting an Inertia request to another host or scheme returns
  `409 Conflict` + `X-Inertia-Location` instead of `303 Location`; the Inertia
  client then loads the target as a full page instead of an XHR to a foreign
  origin. Same-origin redirects stay `303`.

### Mounting inside Laravel Go

Laravel Go ships its own `inertia.Middleware`. Do not stack it around the
Quaestor handler: two Inertia stacks disagree about the asset version, and each
`409` points the client at the other stack's version - a reload loop. Either
mount Quaestor outside that middleware group, or align the versions
(`Adapter.InertiaVersion` with the middleware's version) and keep exactly one
source of shared props and root view.

## Diagnostics

`Env` decides how much detail leaves the process:

- `local` / `development`: handler errors (list, create, update, delete, bulk
  delete, export, relation actions) are logged through `Adapter.Logger`
  (`slog.Default()` when nil) and the underlying error is appended to the 4xx/5xx
  response. Unknown YAML keys and hook targets that do not match a loaded
  resource are logged once as warnings. The Builder is served too.
- `production`: the same errors are logged, but responses stay generic - SQL
  statements, table names and paths are never sent to the client.

`Adapter.Validate()` is called by `RegisterRoutes`/`Handler`; it reports a nil
`Loader` or `Repo` and registration panics with the explicit message instead of
serving 404s or empty lists:

```go
if err := adapter.Validate(); err != nil {
    log.Fatal(err) // Adapter.Loader is nil: set it with NewSchemaLoader(...)
}
```

A `SchemaLoader` in dev mode also warns about unknown keys (matching
`spec/resource.schema.json`'s `additionalProperties: false`) and logs reload
failures instead of dropping them.

## Repository interfaces

- `CRUDRepository` - list, find, create, update, delete, bulk delete.
- `RelationOptionsRepository` - options for relation fields.
- `Repository` - CRUD + relation options (what `Repo` needs).
- `RelationRepository` - optional capability implemented by `SQLRepository`:
  related records, available options, attach/detach/sync and related CRUD.
- `PivotRepository` - optional capability for pivot-column updates
  (`UpdatePivot`); `SQLRepository` implements it.
- `TransactionalRepository` - `InTransaction`; `SQLRepository` implements it,
  so relation writes share the parent's transaction.

`SQLRepository` builds only parameterized SQL from whitelisted identifiers.

## Custom repository

`Adapter.Repo` is a `Repository`, so any implementation can replace
`SQLRepository`. Wrapping it is the shortest route:

```go
// auditRepo logs deletes, then delegates to the SQL repository.
type auditRepo struct {
	*laravelgo.SQLRepository
	log *log.Logger
}

// Delete overrides the promoted method; the rest of Repository is inherited.
func (r *auditRepo) Delete(ctx context.Context, res *laravelgo.Resource, id string) error {
	r.log.Printf("delete %s/%s", res.Resource, id)
	return r.SQLRepository.Delete(ctx, res, id)
}

func newAdapter(db *sql.DB) *laravelgo.Adapter {
	return &laravelgo.Adapter{
		Loader: laravelgo.NewSchemaLoader("admin/resources", false),
		Repo: &auditRepo{
			SQLRepository: laravelgo.NewSQLRepository(db, laravelgo.DialectPostgres),
			log:           log.Default(),
		},
	}
}
```

Embedding also promotes the optional capabilities (`InTransaction`,
`UpdatePivot`). Note that `InTransaction` hands its callback a plain
`*SQLRepository`, so overrides apply only outside transactions.

## Extension hooks

```go
hooks := laravelgo.NewHooks()
hooks.ExtendForm("todos", func(f *laravelgo.FormSchema) { /* add fields */ })
hooks.ExtendList("todos", func(l *laravelgo.ListSchema) { /* add columns */ })
hooks.FormBeforeSave("todos", func(res *laravelgo.Resource, data map[string]any) { /* mutate */ })
hooks.FormAfterSaveRelations("todos", func(res *laravelgo.Resource, id any, data map[string]any) {})
```

Available: `ExtendForm`, `ExtendList`, `FormExtendFields`, `FormExtendFieldsBefore`,
`AddTabFields`, `AddSecondaryTabFields`, `RemoveField`, `FormBeforeSave`,
`FormBeforeCreate`, `FormBeforeUpdate`, `FormAfterSave`, `FormAfterCreate`,
`FormAfterUpdate`, `FormAfterSaveRelations`, `FormAfterDelete`, `FormValidate`,
`RegisterAction`, `RegisterActionPermission`.

`RegisterAction` handles October-style `onXxx` buttons posted to
`POST /admin/{resource}/{id}/actions/{handler}`; the handler receives an
`ActionContext` (resource, record id, decoded body, request) and returns an
`ActionResult` (`data`, `redirect`, `flash`). A missing record is a 404 before
the hook, a malformed JSON body a 400 and an oversized one a 413.
`RegisterActionPermission(resource, handler, key)` overrides the model
permission checked for that action (default: the resource's `modelUpdate`; a
delete-like handler can register `modelDelete`).

## Schema loading

```go
loader := laravelgo.NewSchemaLoader("admin/resources", devMode)
loader.Logger = slog.Default() // optional; used for dev-mode warnings
err := loader.Load()           // parse + validate all YAML
res, ok := loader.Get("todos")
all := loader.Resources()       // all resources, sorted by resource name
loader.Reload()                // hot reload in dev
```

## Packaging

`laravelgo.AdminInstall(resourceDir, uiDistDir, uiSource)` scaffolds an app.
The UI bundle is embedded with `go:embed` from `adapters/laravel-go/ui/dist`.
Rebuild and sync it with `npm run build:go-assets`; `npm run check:go-assets`
verifies it matches `packages/ui/dist` (used by CI).
