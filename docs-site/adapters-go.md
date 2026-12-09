---
description: The Go adapter for Quaestor - Adapter fields, routes, repository interfaces, extension hooks, schema loading and packaging.
---

# Go adapter

`adapters/laravel-go` - the reference implementation (`github.com/quaestor/laravel-go`,
Go 1.27). It embeds the prebuilt UI and serves the whole admin panel.

## Adapter fields

| Field | Purpose |
| --- | --- |
| `Loader` | `*SchemaLoader` for `admin/resources` |
| `Repo` | `Repository` (SQL or custom) |
| `Hooks` | extension hooks (`NewHooks()`) |
| `Perms` | permission checker `func(*http.Request, string) bool` |
| `Dialect` | SQL dialect (`DialectPostgres`, `DialectMySQL`) |
| `BaseURL` | admin prefix, default `/admin` |
| `AssetURL` | embedded UI base, default `/_quaestor/assets` |
| `UploadDir` / `UploadURL` / `UploadPermission` / `MaxUploadBytes` | uploads |
| `Env` | `local`/`development` enables the Builder |
| `Introspector` | `NewSQLIntrospector(db, dialect)` for the Builder |
| `ResourceDir` | where the Builder writes YAML |

## Routing

```go
mux := http.NewServeMux()
adapter.RegisterRoutes(mux)   // mount everything on your own mux
// or: http.Handle("/admin", adapter.Handler())
```

| Method | Path |
| --- | --- |
| GET | `/admin` (redirects to the first resource) |
| GET | `/admin/{resource}` |
| GET | `/admin/{resource}/create` |
| GET | `/admin/{resource}/{id}/edit` |
| GET | `/admin/{resource}/{id}/preview` |
| POST | `/admin/{resource}` |
| PUT / PATCH | `/admin/{resource}/{id}` |
| DELETE | `/admin/{resource}/{id}` |
| POST | `/admin/{resource}/bulk-delete` |
| GET / POST | `/admin/{resource}/{id}/{relation}` |
| PUT / DELETE | `/admin/{resource}/{id}/{relation}/{relatedId}` |
| POST | `/admin/upload` |
| GET | `/_quaestor/uploads/{file}` |
| GET | `/_quaestor/assets/*` |
| GET | `/admin/builder` (dev only) |

## Repository interfaces

- `CRUDRepository` - list, find, create, update, delete, bulk delete.
- `RelationOptionsRepository` - options for relation fields.
- `Repository` - CRUD + relation options (what `Repo` needs).
- `RelationRepository` - optional capability implemented by `SQLRepository`:
  related records, available options, attach/detach/sync and related CRUD.
- `TransactionalRepository` - `InTransaction`; `SQLRepository` implements it,
  so relation writes share the parent's transaction.

`SQLRepository` builds only parameterized SQL from whitelisted identifiers.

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
`FormAfterUpdate`, `FormAfterSaveRelations`, `FormAfterDelete`.

## Schema loading

```go
loader := laravelgo.NewSchemaLoader("admin/resources", devMode)
err := loader.Load()        // parse + validate all YAML
res, ok := loader.Get("todos")
all := loader.Resources()    // navigation tree order
loader.Reload()             // hot reload in dev
```

## Packaging

`laravelgo.AdminInstall(resourceDir, uiDistDir, uiSource)` scaffolds an app.
The UI bundle is embedded with `go:embed` from `adapters/laravel-go/ui/dist`.
