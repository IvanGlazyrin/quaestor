# Quaestor

Universal **schema-driven admin panel** in the style of October CMS. One YAML
file per resource produces a full CRUD UI + API, and the frontend is fully
decoupled from the backend language.

The source lives at [github.com/IvanGlazyrin/quaestor](https://github.com/IvanGlazyrin/quaestor).

## Architecture (3 layers)

1. **Contract** (`spec/`)
   - `spec/inertia-contract.ts` - shared TypeScript types: `ResourceSchema`,
     `ListProps`, `FormProps`, `BuilderProps`, `Paginated`, `NavigationGroup`, ...
   - `spec/resource.schema.json` - JSON Schema (draft 2020-12) validating
     `admin/resources/*.yaml`
   - `spec/examples/todos.yaml` - reference resource
2. **UI core** (`packages/ui/`, `@quaestor/ui`)
   - React + TypeScript + Tailwind + shadcn/ui + Inertia.js + TanStack Table +
     React Hook Form
   - Depends **only** on `@quaestor/spec` - no Eloquent, Go-struct or Rust-macro
     coupling
   - Built with Vite into a static bundle, embedded by backends
   - Pages: `ResourceIndex`, `ResourceForm`, `Builder`
   - Engines: `ListEngine`, `FilterEngine`, `FormEngine`, `RelationManager`
   - `WidgetRegistry` with built-in widgets and `registerCustomWidget`
   - Laravel-style `rules` validation plus `dependsOn` / `trigger`
3. **Backend adapters** (`adapters/`)
   - `adapters/laravel-go/` - reference Go adapter
   - `adapters/laravel-php/` - partial; `adapters/laravel-rust/` - not implemented yet

## Resource schema

```yaml
resource: todos
table: todos
label: Todos
icon: check-square
permissions: { view: todos.todos.view, manage: todos.todos.manage }

list:
  defaultSort: { field: created_at, dir: desc }
  searchable: [title, description]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: title, label: Title, type: text, sortable: true }
    - { name: is_done, label: Done, type: switch }
  filters:
    - { name: is_done, label: Only done, type: checkbox }

form:
  fields:
    title: { label: Title, type: text, span: left, rules: "required|max:255" }
    is_done: { label: Done, type: switch, default: false }
  tabs:
    Details:
      description: { label: Description, type: textarea }
  secondaryTabs:
    Status:
      created_at: { label: Created at, type: datetime, readonly: true }
```

## Relations

Declare a `relationManager` on a form field to manage related records from the
form page:

```yaml
form:
  fields:
    fans:
      type: relation
      label: Fans
      relationManager:
        kind: belongsToMany          # hasMany | belongsToMany | belongsTo | morphMany | morphToMany
        relatedTable: fans
        labelField: name
        valueField: id
        pivotTable: activator_fan
        pivotForeignKey: activator_id
        pivotRelatedKey: fan_id
        allowCreate: true
        allowDetach: true
```

The adapter exposes `GET/POST /admin/{resource}/{id}/{relation}` and
`PUT/DELETE /admin/{resource}/{id}/{relation}/{relatedId}`. Form submissions
also synchronize declared relations inside the save transaction (pivot sync,
nested hasMany/morphMany children, belongsTo, deferred binding). All table and
column names come from YAML and are identifier-validated; all values are bound
SQL parameters.

## Guardrails

- **Whitelist security** - table/column/sort/filter names are validated against
  trusted YAML, identifier-checked, and all values are bound as SQL parameters.
  Nothing from HTTP is interpolated into SQL.
- **UI independence** - `packages/ui` depends only on the spec contract.
- **Single UI kit** - base controls come from shadcn/ui.
- **Builder dev-only** - `/admin/builder` is registered only when
  `APP_ENV`/`Env` is `local` or `development`.
- **YAML source of truth** - form/list settings live in repo files, never the DB.

## Go adapter quick start

```go
l := laravelgo.NewSchemaLoader("admin/resources", devMode)
_ = l.Load()

a := &laravelgo.Adapter{
    Loader:  l,
    Repo:    laravelgo.NewSQLRepository(db, laravelgo.DialectPostgres),
    Perms:   func(r *http.Request, key string) bool { /* check user */ return true },
    Hooks:   laravelgo.NewHooks(),
    BaseURL: "/admin",
    Env:     "local",
}

a.Hooks.ExtendForm("todos", func(f *laravelgo.FormSchema) { /* add fields */ })
a.Hooks.ExtendList("todos", func(l *laravelgo.ListSchema) { /* add columns */ })

mux := http.NewServeMux()
a.RegisterRoutes(mux)
```

A new working CRUD appears after adding one YAML file - no controller, no React.

## Development

```bash
npm install
npm test            # JS/TS tests (vitest)
npm run build       # build @quaestor/ui -> packages/ui/dist

cd adapters/laravel-go
go test ./...
go vet ./...
```

The UI bundle is embedded in the Go package with `go:embed`
(`adapters/laravel-go/ui/dist`; copy `packages/ui/dist` there after
`npm run build`).

## License

MIT.
