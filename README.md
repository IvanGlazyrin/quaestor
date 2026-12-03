# quaestor

Universal **schema-driven admin panel** in the style of October CMS. One YAML
file per resource produces a full CRUD UI + API. Frontend is fully decoupled
from backend language.

## Architecture (3 layers)

1. **Contract** — [`spec/`](./spec)
   - `spec/inertia-contract.ts` — shared TypeScript types: `ResourceSchema`, `ListProps`, `FormProps`, `BuilderProps`, `Paginated`, `NavigationGroup`, …
   - `spec/resource.schema.json` — JSON Schema (draft 2020-12) validating `admin/resources/*.yaml`
   - `spec/examples/sensors.yaml` — reference resource
2. **UI core** — [`packages/ui/`](./packages/ui) (`@quaestor/ui`)
   - React + TypeScript + Tailwind + **shadcn/ui** + Inertia.js + TanStack Table + React Hook Form
   - Depends **only** on `@quaestor/spec`. No Eloquent / Go-struct / Rust-macro coupling.
   - Built with Vite into a static bundle (`dist/`), embedded by backends.
   - Pages: `ResourceIndex`, `ResourceForm`, `Builder`
   - Engines: `ListEngine`, `FilterEngine`, `FormEngine`, `RelationManager`
   - `WidgetRegistry` (`text`, `textarea`, `number`, `switch`, `select`, `date`, `repeater`, `relation`, `fileupload`, + `registerCustomWidget`)
   - Layout: sidebar nav groups, breadcrumbs, Sonner notifications, theme toggle
   - Laravel-style `rules` validation (`required|max:64|email|…`) + `dependsOn` / `trigger`
3. **Backend adapters** — [`adapters/`](./adapters)
   - [`adapters/laravel-go/`](./adapters/laravel-go) — reference Go adapter (Phase 2)
   - `adapters/laravel-php/`, `adapters/laravel-rust/` — Phase 4

## Resource schema (`admin/resources/*.yaml`)

```yaml
resource: sensors
table: sensors
label: Датчики
icon: cpu
permissions: { view: telemetry.sensors.view, manage: telemetry.sensors.manage }

list:
  defaultSort: { field: created_at, dir: desc }
  searchable: [serial, location]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: serial, label: Серийный номер, type: text, sortable: true }
    - { name: farm.name, label: Ферма, type: relation }
    - { name: is_active, label: Активен, type: switch }
  filters:
    - { name: is_active, label: Только активные, type: checkbox }
    - { name: farm_id, label: Ферма, type: relation, model: farms, labelField: name }

form:
  fields:
    serial: { label: Серийный номер, type: text, span: left, rules: "required|max:64" }
    farm_id: { label: Ферма, type: relation, relation: farm, labelField: name, span: right }
  tabs:
    Настройки:
      calibration: { label: Калибровка, type: repeater, form: { key: text, value: number } }
  secondaryTabs:
    Статус:
      is_active: { label: Активен, type: switch, default: true }
      created_at: { label: Создан, type: datetime, readonly: true }
```

## Guardrails

- **Whitelist security** — table/column/sort/filter names are validated against
  trusted YAML, identifier-checked, and all values are bound as SQL parameters.
  Nothing from HTTP is interpolated into SQL.
- **UI independence** — `packages/ui` depends only on `spec/inertia-contract.ts`.
- **Single UI kit** — base controls come from shadcn/ui.
- **Go 1.27** — `adapters/laravel-go` `go.mod` targets `go 1.27` (installed `go1.27.3`; only external dep `gopkg.in/yaml.v3`).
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
a.Hooks.ExtendForm("sensors", func(f *laravelgo.FormSchema) { /* add fields */ })
a.Hooks.ExtendList("sensors", func(l *laravelgo.ListSchema) { /* add columns */ })

mux := http.NewServeMux()
a.RegisterRoutes(mux)
// GET    /admin/{resource}
// GET    /admin/{resource}/create
// GET    /admin/{resource}/{id}/edit
// POST   /admin/{resource}
// PUT    /admin/{resource}/{id}
// DELETE /admin/{resource}/{id}
// POST   /admin/{resource}/bulk-delete
// POST   /admin/upload
// GET    /admin/builder   (dev only)
// static /_quaestor/assets/*  (embedded UI)
```

A new working CRUD appears after adding one YAML file — no controller, no React.

## Development

```bash
npm install
npm test            # JS/TS tests (vitest)
npm run build       # build @quaestor/ui -> packages/ui/dist

# Go adapter
cd adapters/laravel-go
go test ./...
go vet ./...
```

UI bundle is embedded in the Go package via `go:embed`
(`adapters/laravel-go/ui/dist`; copy `packages/ui/dist` there after `npm run build`).
