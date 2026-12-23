---
title: Rust adapter
keywords: Rust admin panel adapter, laravel-rust, Inertia, query builder
description: The Rust adapter for Quaestor - crate layout, Laravel Rust integration and current status.
---

# Rust adapter

`adapters/laravel-rust` - crate `quaestor-laravel-rust`, a library that
implements the adapter side of `spec/inertia-contract.ts` on
[Laravel Rust](https://laravel.com/rust) 0.5 (`Router`, `laravel::inertia`, the
database query builder).

## Dependencies

```toml
[dependencies]
laravel-rust = { version = "0.5", features = ["database-sqlite"] }
serde = { version = "1", features = ["derive"] }
serde_json = "1"
serde_urlencoded = "0.7"
serde_yaml_ng = "0.10"
indexmap = { version = "2", features = ["serde"] }
```

`database-sqlite` is enabled so the crate builds and tests out of the box;
applications using PostgreSQL or MySQL enable that driver on their own
`laravel-rust` dependency (Cargo features are additive).

## Usage

Register the admin routes from a route file:

```rust
use laravel::prelude::*;
use quaestor_laravel_rust::Admin;

fn web(route: &mut Router) {
    Admin::from_env().routes(route);
}
```

`Admin::routes` registers `GET /admin/{resource}`, `GET /admin/{resource}/create`
and `GET /admin/{resource}/{id}/edit`, and attaches `HandleInertiaRequests` to
them. Mount the route file in the `web` group (`routing.web(routes::web::routes)`)
so sessions and CSRF protection are available, and provide the Inertia root view
(`resources/views/app.html` with `{{ inertia }}`) plus the UI bundle and Vite
manifest like any Laravel Rust Inertia application.

Configuration comes from the environment or from the builder:

| Variable                     | Meaning                                      | Default            |
| ---------------------------- | -------------------------------------------- | ------------------ |
| `QUAESTOR_RESOURCE_PATH`     | YAML resource directory                      | `admin/resources`  |
| `QUAESTOR_DEV` / `APP_DEBUG` | Re-scan schemas on every access (hot reload) | off                |
| `QUAESTOR_ADMIN_URL`         | Admin base URL                               | `/admin`           |
| `QUAESTOR_PER_PAGE_CAP`      | Maximum `perPage`                            | `500`              |
| `QUAESTOR_PERMISSIONS`       | Comma-separated granted permission keys      | none               |
| `QUAESTOR_ASSET_VERSION`     | Inertia asset version override               | Vite manifest hash |

## What is implemented

- `SchemaLoader`: YAML -> typed `Resource` with validation, duplicate-key
  detection, an `Arc` cache in production and hot reload in dev mode.
- Shared props through the framework's Inertia middleware:
  `contractVersion` (1), `navigation`, `permissions`, `currentUrl`, `adminUrl`.
- Handlers return `laravel::inertia::Page` for `ResourceIndex` and
  `ResourceForm`, with props matching the contract (`resource`, `records`,
  `query`, `baseUrl`, `canView`, `canManage`, ...).
- List queries on Laravel's query builder: whitelisted sort/filters, bound
  values, `defaultSort`, capped `perPage`, count + page fetch, records decoded
  to JSON.
- String permission keys (`view`, `manage`, `modelCreate`, ...), with `*`
  granting everything.

## Not implemented yet

Write endpoints, uploads, bulk actions, permission middleware, relation
managers, the Builder, and UI asset embedding (the old `rust-embed` over a
non-existent `ui/dist` was removed; serve the built UI from `public/`).

The Go adapter remains the reference implementation.
