---
title: Configuration
keywords: Quaestor adapter configuration, Go admin panel options, Inertia props
description: Every Quaestor adapter option - BaseURL, AssetURL, uploads,
  permissions, SQL dialect, schema loading and Builder configuration.
---

# Configuration

All adapter options are optional except `Loader` and `Repo` - and, outside
`Env: local` / `development`, `Perms`: without a permission checker every
check would pass, so `Validate()` reports it and `RegisterRoutes` panics. The
other defaults are sensible for local development.

## Adapter fields

| Field              | Default                        | Purpose                                                                                                                                  |
| ------------------ | ------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `Loader`           | required                       | `*SchemaLoader` reading `admin/resources`                                                                                                |
| `Repo`             | required                       | `Repository` implementation (SQL or custom)                                                                                              |
| `Hooks`            | `NewHooks()`                   | extension hooks                                                                                                                          |
| `Perms`            | allow all in local/development | permission checker `func(*http.Request, string) bool`; required outside local/development (`Validate()` errors, `RegisterRoutes` panics) |
| `Dialect`          | `DialectPostgres`              | SQL dialect used by Builder migration generation; repository queries use the dialect passed to `NewSQLRepository`                        |
| `BaseURL`          | `/admin`                       | admin route prefix                                                                                                                       |
| `AssetURL`         | `/_quaestor/assets`            | embedded UI asset base                                                                                                                   |
| `UploadDir`        | temp dir                       | uploaded file storage                                                                                                                    |
| `UploadURL`        | `/_quaestor/uploads`           | upload serve base                                                                                                                        |
| `UploadPermission` | -                              | permission key for upload writes (and for serving when set)                                                                              |
| `MaxUploadBytes`   | 16 MB                          | upload size limit                                                                                                                        |
| `Env`              | -                              | `local`/`development` enables the Builder                                                                                                |
| `Introspector`     | -                              | enables the Builder database tab                                                                                                         |
| `ResourceDir`      | `admin/resources`              | where the Builder writes YAML                                                                                                            |
| `NavigationConfig` | -                              | `*NavigationConfig`: `layout`, `side`, `style`, `tree`, `collapsible`                                                                    |
| `Navigation`       | -                              | static navigation tree (`[]NavigationGroup`) injected instead of the loader-built one                                                    |
| `NavigationFunc`   | -                              | per-request navigation builder `func(*http.Request) []NavigationGroup`; takes precedence over `Navigation`                               |
| `Branding`         | -                              | `*NavigationBranding`: `title`, `logoUrl`, `logoAlt`, `href`, `icon`                                                                     |
| `Permissions`      | -                              | optional `func(*http.Request) []string` forwarded as the `permissions` shared prop                                                       |
| `Logger`           | `slog.Default()`               | `*slog.Logger` for operational errors and dev-mode warnings                                                                              |
| `Locale`           | -                              | UI locale forwarded as the `locale` shared prop (UI defaults to `ru`)                                                                    |
| `Translations`     | -                              | flat UI translation overrides forwarded as `translations`                                                                                |

### Navigation shared props

The Go adapter forwards `navigationConfig` + `branding` Inertia props when
these fields are set, plus `currentUrl` for active navigation matching and the
`adminUrl` / `uploadUrl` shared props. Set
`Adapter.Navigation` to replace the loader-built tree with a static one, or
`Adapter.NavigationFunc` to build it per request; both are filtered
recursively by permission before being sent. See
[Customization → Navigation](/customization#navigation-layout-branding)
for recursive `children`, `icon` / `iconUrl`, layouts, permissions, responsive
behavior and a complete React example.

```go
adapter := &laravelgo.Adapter{
    Loader:           loader,
    Repo:             laravelgo.NewSQLRepository(db, laravelgo.DialectMySQL),
    Hooks:            laravelgo.NewHooks(),
    Perms:            myPermissionChecker,
    BaseURL:          "/admin",
    UploadPermission: "uploads.manage",
    Env:              os.Getenv("APP_ENV"),
    Introspector:     laravelgo.NewSQLIntrospector(db, laravelgo.DialectMySQL),
    ResourceDir:      "admin/resources",
}

tree := false
collapsible := true

adapter.NavigationConfig = &laravelgo.NavigationConfig{
    Layout:      "top",     // "sidebar" | "top"
    Side:        "left",    // "left" | "right"
    Style:       "modern",  // "classic" | "modern" | "compact"
    Tree:        &tree,     // pointers preserve explicit `false`
    Collapsible: &collapsible,
}
adapter.Branding = &laravelgo.NavigationBranding{
    Title:   "Farm Admin",
    LogoURL: "/images/logo.svg", // JSON `logoUrl`
    LogoAlt: "Farm Admin",       // JSON `logoAlt`
    Href:    "/admin",
    Icon:    "sprout",           // Lucide fallback when no logo
}
// Optional: expose granted keys so the UI can enforce recursive child permissions.
adapter.Permissions = func(r *http.Request) []string { return grantedPermissions(r) }

// Optional: inject a curated navigation tree instead of the loader-built one.
adapter.NavigationFunc = func(r *http.Request) []laravelgo.NavigationGroup {
    return []laravelgo.NavigationGroup{{
        Label: "Operations",
        Items: []laravelgo.NavigationItem{{
            Resource: "sheds", Label: "Sheds", URL: "/admin/shed", Icon: "warehouse",
            Children: []laravelgo.NavigationItem{
                {Resource: "archive", Label: "Archive", URL: "/admin/shed/archive"},
            },
        }},
    }}
}
```

## Schema loading

```go
loader := laravelgo.NewSchemaLoader("admin/resources", devMode)
err := loader.Load()      // parse + validate every YAML file
res, ok := loader.Get("todos")
all := loader.Resources()  // all resources, sorted by resource name
loader.Reload()           // re-read from disk (dev mode)
```

- `devMode = true` enables hot reload (re-reading files on change). The
  Builder is a separate switch: it mounts only when `Adapter.Env` is
  `local`/`development`.
- Invalid identifiers and malformed relation metadata make `Load` fail
  loudly. The Go adapter decodes into typed structs, so keys it does not
  know are ignored (dev mode logs a warning for each); `spec/resource.schema.json`
  is the full contract.

## Routing

```go
mux := http.NewServeMux()
adapter.RegisterRoutes(mux)
// or mount the whole handler under a prefix - match the bare path and the subtree:
h := adapter.Handler()
mux.Handle("/admin", h)
mux.Handle("/admin/", h)
```

Mount the asset and upload paths as well when you embed the handler this way;
see the [Go adapter](/adapters-go#routing) page for the full route list and a
Laravel Go example.

## Database

`SQLRepository` supports PostgreSQL and MySQL/MariaDB:

```go
repo := laravelgo.NewSQLRepository(db, laravelgo.DialectMySQL)
```

Identifiers are whitelisted from YAML; values are always bound parameters.

## Permissions

`Perms` decides access to resources and actions. Read
[Permissions & auth](/permissions).

## Uploads

`UploadDir`, `UploadURL`, `UploadPermission` and `MaxUploadBytes` configure file
handling. Read [Uploads & security](/uploads).

## Localization

`Locale` and `Translations` are forwarded to the UI as shared props. The UI
ships Russian (default) and English dictionaries; overrides are keyed by
translation key or by the canonical Russian source text.

```go
adapter.Locale = "en"
adapter.Translations = map[string]string{"common.save": "Apply"}
```

See [Customization → Localization](/customization#localization).

## Builder

The Builder mounts only when `Env` is `local` or `development`, and its
database tab needs an `Introspector`. Read [Builder](/builder).

## Environment

In development set `Env=local`; in production leave it empty or
`production` - the Builder is then never registered.
