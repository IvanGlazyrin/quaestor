---
title: Getting started
keywords: Quaestor install, Go admin panel setup, first CRUD resource, Laravel Go admin
description: Install the Quaestor Go adapter, configure it, create your first
  YAML resource and get a working CRUD admin panel.
---


# Getting started

This page walks you from zero to a working admin panel, in order:
requirements → install → configure → first resource → result.

## 1. Requirements

- **Go 1.27** - the reference adapter (`adapters/laravel-go`).
- **A SQL database** - PostgreSQL or MySQL/MariaDB (SQLite works in tests).
- **Node.js 20+** - only if you build the UI or the documentation.

## 2. Install

Add the Go adapter to your application:

```bash
go get github.com/IvanGlazyrin/quaestor/adapters/laravel-go
```

If you are working on this repository instead, see
[Working on this repository](#working-on-this-repository) at the bottom.

## 3. Configure

Wire the adapter in your application. This is a complete `main.go` you can run:

```go
package main

import (
    "database/sql"
    "log"
    "net/http"

    _ "github.com/go-sql-driver/mysql"
    laravelgo "github.com/IvanGlazyrin/quaestor/adapters/laravel-go"
)

func main() {
    db, err := sql.Open("mysql", "root@tcp(127.0.0.1:3306)/app?parseTime=true")
    if err != nil {
        log.Fatal(err)
    }

    loader := laravelgo.NewSchemaLoader("admin/resources", true) // true = hot reload
    if err := loader.Load(); err != nil {
        log.Fatal(err)
    }

    adapter := &laravelgo.Adapter{
        Loader:  loader,
        Repo:    laravelgo.NewSQLRepository(db, laravelgo.DialectMySQL),
        Hooks:   laravelgo.NewHooks(),
        BaseURL: "/admin",
        Env:     "local", // Builder only in local/development
    }

    mux := http.NewServeMux()
    adapter.RegisterRoutes(mux)
    log.Println("admin on http://localhost:8000/admin")
    log.Fatal(http.ListenAndServe(":8000", mux))
}
```

Install the MySQL driver with `go get github.com/go-sql-driver/mysql` (use
`DialectPostgres` + `github.com/jackc/pgx` for PostgreSQL). Every option is
explained on the [Configuration](/configuration) page.

`Env` also controls diagnostics. In `local`/`development`, handler errors are
logged and their text is appended to the HTTP response, unknown YAML keys and
hooks that target a missing resource are logged as warnings, and the Builder is
available. In `production`, errors are still logged (via `Adapter.Logger`,
`slog.Default()` by default) but responses stay generic, so SQL and file paths
never reach the client.

The example leaves `Perms` unset, which allows every request - fine for local
development, but add a permission checker before deploying
(see [Permissions & auth](/permissions)).

## 4. First resource

Create the table:

```sql
CREATE TABLE todos (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    title VARCHAR(255) NOT NULL
);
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

The table must exist in your database. The full schema reference is on the
[Resource schema](/resource-schema) page.

## 5. First result

Run your app and open `http://localhost:8000/admin/todos`:

- `/admin` redirects to the first resource;
- the list shows your columns, with search, sorting and pagination;
- create, edit, preview and delete work out of the box;
- `admin/resources` is re-read on change in dev mode.

If the resource does not appear, check that the YAML validates:
`loader.Load()` returns an error for invalid identifiers or malformed
relation metadata. With `Env: "local"` or `"development"` the Go adapter also
logs a warning for each unknown YAML key and for hooks that target a resource
that does not exist, so typos are reported instead of silently ignored.
`RegisterRoutes`/`Handler` refuse to mount an adapter with a nil `Loader` or
`Repo` and panic with an explicit message.

## Next

1. [Configuration](/configuration) - adapter options.
2. [Resource schema](/resource-schema) - every YAML key.
3. [Examples](/examples) - complete resource files.
4. [Widgets](/widgets) - all field types.
5. [Relations](/relations), [Validation](/validation), [October compatibility](/october-compatibility).
6. [Builder](/builder), [Permissions & auth](/permissions), [Uploads & security](/uploads).
7. [Adapters](/adapters-go) - Go, PHP, Rust.

## Working on this repository

```bash
npm install
npm test            # UI/TS tests (vitest)
npm run build       # build every workspace (spec + @quaestor/ui -> packages/ui/dist)
npm run build:ui    # build @quaestor/ui (root prebuild:ui builds @quaestor/spec first)
npm run docs:dev    # documentation site (builds the widget demo first)

cd adapters/laravel-go
go test ./...
go vet ./...
```

The embedded UI lives in `adapters/laravel-go/ui/dist`. After changing the UI,
run `npm run build:go-assets` to rebuild and sync it; `npm run check:go-assets`
verifies the embedded copy matches `packages/ui/dist` (this check runs in CI).
