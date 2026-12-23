# laravel-rust adapter

Laravel Rust adapter for Quaestor, implementing the adapter side of
[`spec/inertia-contract.ts`](../../spec/inertia-contract.ts).

The crate is a library: your Laravel Rust application registers its admin
routes, and the adapter renders the Inertia pages. It is built on
`laravel-rust` 0.5 (`Router`, `laravel::inertia`, the database query builder).

## What it does

- **Schemas** - `SchemaLoader` reads `admin/resources/*.yaml` into typed
  `Resource` structures (`src/schema.rs`). In dev mode every access re-scans
  the directory (hot reload); otherwise the parsed schemas are cached and
  shared through an `Arc`.
- **Routes** - `Admin::routes` registers, under the admin base URL:
  - `GET /admin/{resource}` - `ResourceIndex` page
  - `GET /admin/{resource}/create` - `ResourceForm` (create)
  - `GET /admin/{resource}/{id}/edit` - `ResourceForm` (edit)
- **Inertia** - `HandleInertiaRequests` shares `contractVersion` (1),
  `navigation`, `permissions`, `currentUrl` and `adminUrl` with every page,
  through `laravel::inertia::Middleware`. Handlers return
  `laravel::inertia::Page`.
- **Lists** - request parameters are normalized against the schema
  (`src/query.rs`): page size is capped (500 by default), `sort`/`dir` are
  whitelisted, the schema `defaultSort` fills in, and filters are accepted only
  when declared (`filters[name]=value`, October `|`/`..` date ranges). The query
  itself is built with Laravel's query builder (`col(...).like/eq/ge/between`,
  bound values) and paginated with count + `for_page`.
- **Forms** - `ResourceForm` props carry the schema, the record (edit), the
  submit URL and method.
- **Permissions** - string permission keys from the schema (`view`, `manage`,
  `modelCreate`, ...); `*` grants everything, and a resource that declares no
  permission is open.

## Usage

```rust
use laravel::prelude::*;
use quaestor_laravel_rust::Admin;

fn web(route: &mut Router) {
    Admin::from_env().routes(route);
}
```

In `src/app.rs` register that route file in the `web` group so sessions and
CSRF protection are available:

```rust
routing.web(routes::web::routes)
```

Configuration comes from the environment (`Admin::from_env`) or the builder
methods (`Admin::new(SchemaLoader::new(dir, dev)).with_base_url(...)`).

| Variable                     | Meaning                                 | Default            |
| ---------------------------- | --------------------------------------- | ------------------ |
| `QUAESTOR_RESOURCE_PATH`     | YAML resource directory                 | `admin/resources`  |
| `QUAESTOR_DEV` / `APP_DEBUG` | Re-scan schemas on every access         | off                |
| `QUAESTOR_ADMIN_URL`         | Admin base URL                          | `/admin`           |
| `QUAESTOR_PER_PAGE_CAP`      | Maximum `perPage`                       | `500`              |
| `QUAESTOR_PERMISSIONS`       | Comma-separated granted permission keys | none               |
| `QUAESTOR_ASSET_VERSION`     | Inertia asset version override          | Vite manifest hash |

The app still provides the Inertia root view (`resources/views/app.html` with
`{{ inertia }}`), the UI bundle and the Vite manifest, as for any Laravel Rust
Inertia application.

## What is not implemented yet

- Write endpoints (store/update/delete), uploads and bulk actions
- Permission middleware (the props report `canView`/`canManage`, the routes do
  not enforce them yet)
- Relation managers, the Builder, navigation beyond grouping resources
- UI asset embedding: the old `rust-embed` over `ui/dist` was removed because
  the directory does not exist in this repository; serve the built UI from
  `public/` (or a Vite dev server) instead.

## Tests

```shell
cargo test
```

Unit tests cover schema parsing/validation/caching, query normalization and
SQL execution against SQLite in memory; `tests/admin_routes.rs` boots a Laravel
application and asserts the Inertia JSON of the admin pages.

The reference implementation is `../laravel-go`.
