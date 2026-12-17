# quaestor

Universal **schema-driven admin panel** in the style of October CMS. One YAML
file per resource produces a full CRUD UI + API. Frontend is fully decoupled
from backend language.

## Architecture (3 layers)

1. **Contract** — [`spec/`](./spec)
   - `spec/inertia-contract.ts` — shared TypeScript types: `ResourceSchema`, `ListProps`, `FormProps`, `BuilderProps`, `Paginated`, `NavigationGroup`, …
   - `spec/resource.schema.json` — JSON Schema (draft 2020-12) validating `admin/resources/*.yaml`
   - `spec/examples/todos.yaml` — reference resource
2. **UI core** — [`packages/ui/`](./packages/ui) (`@quaestor/ui`)
   - React + TypeScript + Tailwind + **shadcn/ui** + Inertia.js + TanStack Table + React Hook Form
   - Depends **only** on `@quaestor/spec`. No Eloquent / Go-struct / Rust-macro coupling.
   - Built with Vite into a static bundle (`dist/`), embedded by backends.
   - Pages: `ResourceIndex`, `ResourceForm`, `Builder`
   - Engines: `ListEngine`, `FilterEngine`, `FormEngine`, `RelationManager`
   - `WidgetRegistry` (44 registered types - core: `text`, `textarea`, `number`, `switch`, `select`, `date`, `repeater`, `relation`, `fileupload`, `richtext`, `codeeditor`, … - plus `registerWidget` / `WidgetRegistry.registerCustomWidget`)
   - Layout: sidebar nav groups, breadcrumbs, Sonner notifications, theme toggle
   - Laravel-style `rules` validation (`required|max:64|email|…`) + `dependsOn` / `trigger`
3. **Backend adapters** — [`adapters/`](./adapters)
   - [`adapters/laravel-go/`](./adapters/laravel-go) — reference Go adapter (Phase 2)
   - `adapters/laravel-php/`, `adapters/laravel-rust/` — Phase 4

## Resource schema (`admin/resources/*.yaml`)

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
    - { name: project.name, label: Project, type: relation }
    - { name: is_done, label: Done, type: switch }
  filters:
    - { name: is_done, label: Only done, type: checkbox }
    - { name: project_id, label: Project, type: relation, model: projects, labelField: name }

form:
  fields:
    title: { label: Title, type: text, span: left, rules: "required|max:255" }
    project_id: { label: Project, type: relation, relation: project, labelField: name, span: right }
  tabs:
    Details:
      description: { label: Description, type: textarea }
      tags: { label: Tags, type: repeater, form: { name: { type: text } } }
  secondaryTabs:
    Status:
      is_done: { label: Done, type: switch, default: false }
      created_at: { label: Created at, type: datetime, readonly: true }
```

## Guardrails

- **Whitelist security** — table/column/sort/filter names are validated against
  trusted YAML, identifier-checked, and all values are bound as SQL parameters.
  Nothing from HTTP is interpolated into SQL.
- **UI independence** — `packages/ui` depends only on `spec/inertia-contract.ts`.
- **Single UI kit** — base controls come from shadcn/ui.
- **Go 1.27** — `adapters/laravel-go` `go.mod` targets `go 1.27` (installed `go1.27.3`; external deps `gopkg.in/yaml.v3` and `modernc.org/sqlite` for tests).
- **Builder dev-only** — `/admin/builder` is registered only when
  `APP_ENV`/`Env` is `local`/`development`.
- **YAML source of truth** — form/list settings live in repo files, never the DB.

## Go adapter (Phase 2)

```go
l := laravelgo.NewSchemaLoader("admin/resources", devMode)
_ = l.Load()

a := &laravelgo.Adapter{
    Loader: l,
    Repo:   laravelgo.NewSQLRepository(db, laravelgo.DialectPostgres),
    Perms:  func(r *http.Request, key string) bool { /* check user */ return true },
    Hooks:  laravelgo.NewHooks(),
    BaseURL: "/admin",
    Env:    "local", // or APP_ENV
}

// extension hooks
a.Hooks.ExtendForm("todos", func(f *laravelgo.FormSchema) { /* add fields */ })
a.Hooks.ExtendList("todos", func(l *laravelgo.ListSchema) { /* add columns */ })

mux := http.NewServeMux()
a.RegisterRoutes(mux)
// GET    /admin                              (redirects to first resource)
// GET    /admin/{resource}
// GET    /admin/{resource}/create
// GET    /admin/{resource}/{id}/edit
// GET    /admin/{resource}/{id}/preview
// POST   /admin/{resource}
// PUT    /admin/{resource}/{id}
// PATCH  /admin/{resource}/{id}
// DELETE /admin/{resource}/{id}
// POST   /admin/{resource}/bulk-delete
// GET    /admin/{resource}/export
// POST   /admin/{resource}/import
// GET    /admin/{resource}/{id}/{relation}
// POST   /admin/{resource}/{id}/{relation}
// PUT    /admin/{resource}/{id}/{relation}/{relatedId}
// DELETE /admin/{resource}/{id}/{relation}/{relatedId}
// POST   /admin/upload
// GET    /_quaestor/uploads/{file}
// GET    /admin/builder   (dev only)
// static /_quaestor/assets/*  (embedded UI)
```

A new working CRUD appears after adding one YAML file — no controller, no React.

## Development

```bash
npm install
npm test                # JS/TS tests (vitest)
npm run build           # build every workspace (spec + @quaestor/ui -> packages/ui/dist)
npm run build:ui        # build @quaestor/ui (root prebuild:ui builds @quaestor/spec first)
npm run build:go-assets # rebuild + sync the embedded Go UI bundle
npm run check:go-assets # verify the embedded bundle is in sync (CI)

# Go adapter
cd adapters/laravel-go
go test ./...
go vet ./...
```

On Windows PowerShell, `npm.ps1` / `npx.ps1` may be blocked by the execution
policy - use `npm.cmd` / `npx.cmd` instead.

UI bundle is embedded in the Go package via `go:embed`
(`adapters/laravel-go/ui/dist`; `npm run build:go-assets` rebuilds and copies it).

## Contributing

Prerequisites, quality gates, the agent workflow rule and the release
checklist live in [CONTRIBUTING.md](./CONTRIBUTING.md).
