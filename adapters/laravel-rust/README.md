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
  - `POST /admin/{resource}/bulk-delete` - delete the selected ids
  - `POST /admin/upload` - store one uploaded file
  - `GET /_quaestor/uploads/{file}` - serve a stored upload (outside the
    admin prefix; the URL is configurable)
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
  against the database), including the child fields of `nestedform` (keyed
  `field.child`) and `repeater` (keyed `field.index.child`, with `minItems`/
  `maxItems`), and then narrowed to the columns the schema declares as data
  fields: read-only, disabled and display-only fields are never written, and an
  empty value of a never-read widget (password, hidden) is skipped so an
  untouched input cannot erase a stored secret. On create, the schema `default`
  of read-only fields is applied server-side for real table columns: a
  submitted read-only value can neither suppress nor override it. Invalid input
  answers `422` with an `errors` object; a successful write redirects `303` to
  the list with an Inertia flash message.
- **Bulk actions** - `POST /admin/{resource}/bulk-delete` takes `ids` (a JSON
  array, a form array or a comma-separated string), deletes them through the
  query builder and redirects with a flash message.
- **Uploads** - `POST /admin/upload` stores one multipart `file` on a storage
  disk (`laravel::storage`, `UploadedFile::store`) and answers
  `{url, path, name, size, disk}`; `GET /_quaestor/uploads/{file}` serves it
  through the framework's `FileResponse` (content type, `nosniff`, sandboxing
  CSP, ranges and `HEAD`).
- **Permissions** - string permission keys from the schema (`view`, `manage`,
  `modelCreate`, ...); `*` grants everything, and a resource that declares no
  permission is open. Every route enforces them like the Go adapter: reads
  require `view` + `modelView`, create page/store `manage` + `modelCreate`,
  edit/update `manage` + `modelUpdate`, delete/bulk-delete `manage` +
  `modelDelete`; the props report `canView`/`canManage`/`canCreate`/
  `canUpdate`/`canDelete`. Uploads scoped with `?resource=` require that
  resource's `manage` permission.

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
| `QUAESTOR_UPLOAD_DISK`       | Storage disk for uploads                | default disk       |
| `QUAESTOR_UPLOAD_DIR`        | Directory on that disk                  | `uploads`          |
| `QUAESTOR_UPLOAD_URL`        | URL uploads are served from             | `/_quaestor/uploads` |
| `QUAESTOR_UPLOAD_PERMISSION` | Permission for unscoped uploads         | none               |

The app still provides the Inertia root view (`resources/views/app.html` with
`{{ inertia }}`), the UI bundle and the Vite manifest, as for any Laravel Rust
Inertia application.

## What is not implemented yet

- Relation managers, the Builder, and navigation beyond grouping resources
- `unique`/`exists` are checked but a concurrent insert can still race past
  them (as in Laravel); put a unique index on the column
- Nested validation walks one level (a nested widget's own children are not
  validated) and database-backed rules do not run on nested values
- Field-level upload checks (`accept`/`maxSize` of the schema field): the
  framework's global upload limit applies, and the field is not inspected
- UI asset embedding: the old `rust-embed` over `ui/dist` was removed because
  the directory does not exist in this repository; serve the built UI from
  `public/` (or a Vite dev server) instead.

## Tests

```shell
cargo test
```

Unit tests cover schema parsing/validation/caching, query normalization,
form write filtering, nested field definitions, read-only defaults and the
rule engine; `tests/admin_routes.rs` boots a Laravel application on SQLite in
memory and asserts the Inertia JSON of the admin pages and every endpoint
(create, validation `422`, read/write permission `403`, update, delete, bulk
delete, nested `nestedform`/`repeater` errors, read-only defaults, upload and
serve, read-only and password columns); `tests/rule_vectors.rs` runs the whole
shared fixture (`spec/rule-vectors.json`, 198 vectors) through the Rust rule
engine.

The reference implementation is `../laravel-go`.
