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
  - `POST /admin/{resource}` - store
  - `PUT|PATCH /admin/{resource}/{id}` - update
  - `DELETE /admin/{resource}/{id}` - destroy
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
- **Writes** (`src/form.rs`, `src/validation.rs`) - `POST`, `PUT|PATCH` and
  `DELETE` go through the framework's query builder (`Builder::insert/update/
  delete`, `Values::set`, bound parameters). Submitted values are validated
  against each field's `rules` string (the shared subset from
  `spec/rule-vectors.md`: `required`, `nullable`, `sometimes`, `string`,
  `numeric`, `integer`, `boolean`, `array`, `email`, `url`, `date`, `max`, `min`,
  `between`, `size`, `in`, `not_in`, `regex`, `not_regex`, plus `unique`/`exists`
  against the database) and then narrowed to the columns the schema declares as
  data fields: read-only, disabled and display-only fields are never written,
  and an empty value of a never-read widget (password, hidden) is skipped so an
  untouched input cannot erase a stored secret. Invalid input answers `422`
  with an `errors` object; a successful write redirects `303` to the list with
  an Inertia flash message.
- **Permissions** - string permission keys from the schema (`view`, `manage`,
  `modelCreate`, ...); `*` grants everything, and a resource that declares no
  permission is open. Write routes enforce `create`/`update`/`delete`
  (`modelCreate`/`modelUpdate`/`modelDelete`, falling back to `manage`).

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

- Uploads and bulk actions
- Relation managers, the Builder, navigation beyond grouping resources
- Read routes do not enforce permissions yet (the props report
  `canView`/`canManage`/`canCreate`/`canUpdate`; only write routes check them)
- `unique`/`exists` are checked but a concurrent insert can still race past
  them (as in Laravel); put a unique index on the column
- Nested form validation (`nestedform`/`repeater` children) - only top-level
  fields are validated
- Read-only fields' schema defaults are not applied on create
- UI asset embedding: the old `rust-embed` over `ui/dist` was removed because
  the directory does not exist in this repository; serve the built UI from
  `public/` (or a Vite dev server) instead.

## Tests

```shell
cargo test
```

Unit tests cover schema parsing/validation/caching, query normalization,
form write filtering and the rule engine; `tests/admin_routes.rs` boots a
Laravel application on SQLite in memory and asserts the Inertia JSON of the
admin pages and the write endpoints (create, validation `422`, permission
`403`, update, delete, read-only and password columns);
`tests/rule_vectors.rs` runs the whole shared fixture
(`spec/rule-vectors.json`, 198 vectors) through the Rust rule engine.

The reference implementation is `../laravel-go`.
