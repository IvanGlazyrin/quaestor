# Getting started

## Prerequisites

- **Go 1.27** for the reference adapter (`adapters/laravel-go`).
- **Node.js 20+** with npm for the UI package and documentation.
- Optional: PHP for the `laravel-php` adapter, Rust/cargo for `laravel-rust`.

## Use the Go adapter in an app

```go
import laravelgo "github.com/quaestor/laravel-go"

loader := laravelgo.NewSchemaLoader("admin/resources", true) // true = hot reload in dev
if err := loader.Load(); err != nil {
    log.Fatal(err)
}

adapter := &laravelgo.Adapter{
    Loader:       loader,
    Repo:         laravelgo.NewSQLRepository(db, laravelgo.DialectPostgres),
    Hooks:        laravelgo.NewHooks(),
    Perms:        func(r *http.Request, key string) bool { return true }, // wire your auth here
    BaseURL:      "/admin",
    Env:          "local", // Builder mounts only for local/development
    Introspector: laravelgo.NewSQLIntrospector(db, laravelgo.DialectPostgres),
    ResourceDir:  "admin/resources",
}

mux := http.NewServeMux()
adapter.RegisterRoutes(mux)
```

Create `admin/resources/todos.yaml`:

```yaml
resource: todos
table: todos
label: Todos

list:
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: title, label: Title, type: text, sortable: true }

form:
  fields:
    title: { label: Title, type: text, rules: "required|max:255" }
```

Open `http://localhost:8000/admin/todos` - the list, create, edit and delete
pages are ready with no controller and no React code.

## Scaffolding

`laravelgo.AdminInstall(resourceDir, uiDistDir, uiSource)` creates the resource
directory, optionally copies the UI bundle and writes an example resource.
Wrap it in a console command (for example `admin:install`) and run it once:

```go
func (*AdminInstall) Run(ctx context.Context, c *console.Console) error {
    res, err := laravelgo.AdminInstall("admin/resources", "", "")
    if err != nil {
        return err
    }
    c.Line("admin:install complete")
    c.Line("  resourceDir: " + res.ResourceDir)
    return nil
}
```

## Working on this repository

```bash
npm install
npm test            # UI/TS tests (vitest)
npm run build       # build @quaestor/ui -> packages/ui/dist
npm run docs:dev    # documentation site (builds the widget demo first)

cd adapters/laravel-go
go test ./...
go vet ./...
```

The UI bundle is embedded in the Go package with `go:embed`
(`adapters/laravel-go/ui/dist`). After `npm run build`, copy
`packages/ui/dist` there - the embedded assets are committed.

## Next steps

- [Widgets](/widgets) - every field type with examples.
- [Examples](/examples) - complete resource files.
- [Relations](/relations) - relation managers and relation saving.
- [Builder](/builder) - the dev-only visual constructor.
