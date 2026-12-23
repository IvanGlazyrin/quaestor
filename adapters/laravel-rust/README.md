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
  - `POST /admin/{resource}/reorder` - persist a new list order
  - `GET /admin/{resource}/export` - CSV export of the list selection
  - `POST /admin/{resource}/import` - CSV import
  - `POST /admin/{resource}/{id}/actions/{handler}` - record actions
  - `GET|POST /admin/{resource}/{id}/{relation}` - relation data / attach
  - `PUT|DELETE /admin/{resource}/{id}/{relation}/{relatedId}` - pivot
    update / detach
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
  submit URL and method. On edit the record drops columns of never-read fields
  (password and hidden widgets): a stored secret is never sent back to the UI.
- **Writes** (`src/form.rs`, `src/validation.rs`) - `POST`, `PUT|PATCH` and
  `DELETE` go through the framework's query builder
  (`Builder::insert/insert_get_id/update/delete`, `Values::set`, bound
  parameters). Submitted values are validated
  against each field's `rules` string (the shared subset from
  `spec/rule-vectors.md`: `required`, `nullable`, `sometimes`, `string`,
  `numeric`, `integer`, `boolean`, `array`, `email`, `url`, `date`, `max`, `min`,
  `between`, `size`, `in`, `not_in`, `regex`, `not_regex`, plus `unique`/`exists`
  against the database), including the child fields of `nestedform` (keyed
  `field.child`) and `repeater` (keyed `field.index.child`, with `minItems`/
  `maxItems`), and then narrowed to the columns the schema declares as data
  fields: read-only, disabled and display-only fields are never written, a
  field not visible in the save mode (`updateOnly`, `hiddenOnCreate`,
  `createOnly`, `hiddenOnUpdate` - like the Go adapter's
  `filterSaveDataForMode`) is dropped even when submitted, and an
  empty value of a never-read widget (password, hidden) is skipped so an
  untouched input cannot erase a stored secret. `hidden` is a display flag, not
  a write boundary: like Go and October, a non-empty submitted value of a
  hidden field is saved (it is not validated either), so do not rely on
  `hidden` to keep a column server-owned - use `readonly` for that. On create,
  the schema `default` of read-only fields is applied server-side for real
  table columns: a submitted read-only value can neither suppress nor override
  it. Relation-manager fields are split from the column data and synced after
  the parent row in the same transaction (see Relation managers). Invalid input
  answers `422` with an `errors` object, and so does a submission whose
  whitelisted columns are all empty (nothing would be written, so no success is
  reported; the error is keyed `_form`); a successful write redirects `303` to
  the list with an Inertia flash message.
- **Bulk actions** - `POST /admin/{resource}/bulk-delete` takes `ids` (a JSON
  array, a form array or a comma-separated string), deletes them through the
  query builder and redirects with a flash message.
- **Record actions** (`src/action.rs`) - the October-style `onXxx` extension
  point: a `button` field declares `attributes.data-request: onSave`, the UI
  posts to `POST /admin/{resource}/{id}/actions/{handler}`, and a handler
  registered with `Admin::action(resource, handler, fn)` (`"*"` = every
  resource; registering again replaces the handler) answers. The handler gets
  an `ActionContext` (the resolved resource, the record id, the decoded body
  and an `ActionRequest` snapshot of method/path/query/headers) and returns an
  `ActionResult` with optional `data`, `redirect` and `flash`. The route
  requires `manage`; the handler's model permission defaults to
  `modelUpdate` and is overridden per handler with
  `Admin::action_permission` (a `model*` slot name, a literal key, or `""`
  for none). Errors answer the JSON envelope `{ok:false, handler, error}`:
  `404` for an unknown handler or record, `403` for a missing permission,
  `400` for an unreadable body (`413` for an oversized one, from the
  framework's body limit), `500` for a failing handler. A panic is caught and
  answered `500` as well: it is logged to stderr with the stack captured at
  the panic site, and the client never receives the stack (the message only
  in dev mode).
- **Reordering** (`src/reorder.rs`) - a resource opts in with
  `list.reorder: true` (and optionally `list.reorderColumn`, default
  `sort_order`; the schema validates it as an identifier). Accepted bodies:
  `{"ids": [...]}` (permute the listed records' current sort values),
  October's `{"record_ids": [...], "sort_orders": [...]}` wire format and
  `{"id": 7, "position": 3}` (absolute 1-based rank); `ids` wins. The read runs
  inside the write transaction (with a row lock where the dialect supports
  it); distinct values are permuted so other pages keep theirs, duplicated or
  NULL values renumber the whole table along the desired order. Requires
  `manage` and `modelUpdate`; answers `{ok, ids}` or, for an Inertia request,
  a `303` redirect to the list with a flash. Unknown ids are `404`, malformed
  bodies `400`, and a failing write `500` with the whole reorder rolled back.
- **CSV import/export** (`src/importexport.rs`) - opt-in with
  `list.exportable` / `list.importable`. `GET /admin/{resource}/export`
  streams the current list selection (filters/search/sort) as UTF-8 CSV with
  a BOM, up to 10 000 rows, over the declared visible list columns (or the
  sorted keys of the first row); cells are rendered like the Go adapter
  (booleans `1`/`0`, structures as JSON) and formula injection is
  neutralized (`=`, `+`, `@`, `|`, `%`, non-numeric `-` get a leading
  apostrophe). `POST /admin/{resource}/import` reads a CSV from the multipart
  `file` field or the raw body (10 MB cap), whitelists the header against the
  writable form columns, validates each row with the form rules and inserts
  it through the query builder, answering `{imported, skipped, errors?}`
  (errors capped at 20). Permissions: export needs `view` + `modelView`,
  import `manage` + `modelCreate`; without the opt-in both are `404`.
- **Relation managers** (`src/relation.rs`) - a form field's `relationManager:`
  schema drives the Go adapter's relation endpoints (`GET|POST
/{resource}/{id}/{relation}`, `PUT|DELETE /{resource}/{id}/{relation}/{relatedId}`),
  returning plain JSON `{attached, available}` like Go:
  - reads: `belongsToMany`/`morphToMany` through a pivot `JOIN` (pivot columns
    shaped into a `_pivot` object, JSON-stored pivot widgets decoded),
    `hasMany`/`hasOne`/`morphMany` children by foreign key (+ morph type), and
    `belongsTo`/`morphTo` by the owner's foreign key / polymorphic pair
    (resolved by id _and_ type);
  - `available` options for pivot kinds (not-yet-attached rows, label/value
    columns), with the Go adapter's `perPage`/`page`/`q` controls - 50 rows by
    default, capped at 200;
  - writes: pivot `attach` (one transaction for the whole id list),
    `detach`, pivot-column `update` and `sync`, plus owner-link
    attach/detach for `belongsTo`/`morphTo`; pivot values are whitelisted to
    the declared `pivotFields` and bound as parameters. The Go adapter's
    related-record operations are supported too: a `data` payload on `POST`
    creates a related row (attached afterwards for pivot kinds and
    `belongsTo`; `hasOne` refuses a second child, `morphTo` refuses to create),
    a `data` payload on `PUT` updates the related row and/or its pivot
    columns, and a `PUT` with neither treats the body as the related record.
    Updates and deletes are ownership-checked like Go: children by foreign
    key (+ morph type), pivot rows only while attached to the owner, and
    `belongsTo`/`morphTo` rows only while the owner's link points at them.
    `DELETE` deletes the related row for non-pivot kinds (a pivot row is only
    detached; the related row stays);
  - form saves: a relation-manager field submitted with the main form is
    split from the column data and synced after the parent row in the same
    transaction - pivot kinds `sync` (ids or `{id, ...pivot}` items),
    `hasMany`/`morphMany` items and the single `hasOne` record are created
    (no `id`) or updated (with `id`), and `belongsTo`/`morphTo` write the
    owner's foreign key / polymorphic pair;
  - permissions as in Go: the relation read requires `manage`, and each
    mutation adds the `model*` permission of its action
    (`modelCreate`/`modelUpdate`/`modelDelete`); `allowDetach: false` answers
    `403` on delete;
  - the edit page preloads the contract's `relationManagers` prop
    (`RelationManagerData` per field) with the same 50-row default.
- **Uploads** - `POST /admin/upload` stores one multipart `file` on the
  configured storage disk (`laravel::storage`, `UploadedFile::store`) and
  answers `{url, path, name, size, disk}`; a client-submitted `disk` field is
  ignored - only `QUAESTOR_UPLOAD_DISK` (or `with_upload_disk`) picks the disk.
  When the request names a schema field
  (`?resource=<name>&field=<field>`, as the UI sends for top-level fields),
  that field's `accept` and `maxSize` are enforced like the Go adapter: a file
  over `maxSize` kilobytes answers `413`, and one that fits neither an
  `accept` extension token (`.pdf`, `pdf`) nor a sniffed MIME token
  (`image/*`, `application/pdf`) answers `415` - the client-declared content
  type is never trusted. An unresolvable `?field=` answers `400`. This is
  input validation, not a security boundary: omitting `field` skips it, and
  the framework's global body limit applies in every case.
  `GET /_quaestor/uploads/{file}` serves it through the framework's
  `FileResponse` (content type, `nosniff`, sandboxing CSP, ranges and `HEAD`);
  active content (HTML, SVG, XML, JavaScript - the name's extension comes from
  the file's detected bytes) is forced to download instead of rendering inline
  in the admin origin. Reads are guarded like writes: a configured
  `upload_permission` is required, else a `?resource=` scope requires that
  resource's `manage` permission, else the file is public (stored names are
  unguessable capabilities, as with October's public uploads).
- **Builder** (`src/builder.rs`) - the dev-only visual constructor the UI's
  `Builder` page talks to, ported from the Go adapter's `builder.go` /
  `builder_routes.go`. This adapter has no separate environment: the Builder
  mounts only when the schema loader is in dev mode (`QUAESTOR_DEV` /
  `APP_DEBUG`), and it registers:
  - `GET /admin/builder` - the `Builder` Inertia page: introspected tables,
    the loaded resource YAML (`resources`), the navigation tree,
    `permissionKeys`, `pendingChanges`, `tab`, `baseUrl`, `environment`;
  - `GET /admin/builder/tables` and `POST /admin/builder/introspect` - database
    introspection through the framework's schema inspector
    (`pragma_table_list` / `pragma_table_xinfo` on SQLite,
    `information_schema` on MySQL and PostgreSQL), in the Go adapter's
    `TableInfo` / `DbColumnInfo` / `ForeignKeyInfo` JSON (normalized widget
    types, primary key, foreign keys);
  - `POST /admin/builder/diff` and `POST /admin/builder/migration` - the Go
    adapter's schema diff and SQL generation, with every identifier validated
    and quoted; the dialect is the submitted one (`postgres`, `mysql`,
    `sqlite`), else the connection's driver, else PostgreSQL;
  - `POST /admin/builder/table` and `POST /admin/builder/apply` - generate SQL
    from a table or a schema diff (never raw SQL from HTTP) and optionally
    execute it: DDL requires a loopback client or the `builder.apply`
    permission, like Go's guard;
  - `POST /admin/builder/resource` - validate the resource, write
    `admin/resources/{name}.yaml` (YAML is the only store, nothing goes into
    the database) and reload the loader so the CRUD is immediately available;
    `POST /admin/builder/permissions` - the `view`/`manage` permission keys;
    `POST /admin/builder/model` - a model stub (Rust source, `{name}.rs`,
    where the Go adapter emits Go).
- **Permissions** - string permission keys from the schema (`view`, `manage`,
  `modelCreate`, ...); `*` grants everything, and a resource that declares no
  permission is open. An empty key (`view: ""`) is normalized to "not
  declared" when the schema loads, so it is open as in the Go adapter. Every
  route enforces them like the Go adapter: reads
  require `view` + `modelView`, create page/store `manage` + `modelCreate`,
  edit/update `manage` + `modelUpdate`, delete/bulk-delete `manage` +
  `modelDelete`; reorder requires `manage` + `modelUpdate`, import `manage` +
  `modelCreate`, export `view` + `modelView`, and actions `manage` plus the
  handler's model permission (default `modelUpdate`). The props report `canView`/`canManage`/`canCreate`/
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

Actions are registered on the builder:

```rust
use quaestor_laravel_rust::{ActionFlash, ActionResult, Admin};

Admin::from_env()
    .action("todos", "onSave", |context| {
        // context.resource, context.id, context.data, context.request
        Ok(ActionResult::new().flash(ActionFlash::success("Saved")))
    })
    .action_permission("todos", "onDelete", "modelDelete")
    .routes(route);
```

| Variable                     | Meaning                                 | Default              |
| ---------------------------- | --------------------------------------- | -------------------- |
| `QUAESTOR_RESOURCE_PATH`     | YAML resource directory                 | `admin/resources`    |
| `QUAESTOR_DEV` / `APP_DEBUG` | Re-scan schemas on every access         | off                  |
| `QUAESTOR_ADMIN_URL`         | Admin base URL                          | `/admin`             |
| `QUAESTOR_PER_PAGE_CAP`      | Maximum `perPage`                       | `500`                |
| `QUAESTOR_PERMISSIONS`       | Comma-separated granted permission keys | none                 |
| `QUAESTOR_ASSET_VERSION`     | Inertia asset version override          | Vite manifest hash   |
| `QUAESTOR_UPLOAD_DISK`       | Storage disk for uploads                | default disk         |
| `QUAESTOR_UPLOAD_DIR`        | Directory on that disk                  | `uploads`            |
| `QUAESTOR_UPLOAD_URL`        | URL uploads are served from             | `/_quaestor/uploads` |
| `QUAESTOR_UPLOAD_PERMISSION` | Permission for unscoped uploads         | none                 |

The app still provides the Inertia root view (`resources/views/app.html` with
`{{ inertia }}`), the UI bundle and the Vite manifest, as for any Laravel Rust
Inertia application.

## What is not implemented yet

- Relation search folds case with `LOWER(CAST(..))` and literal LIKE escaping,
  like Go. SQLite's `LOWER` folds ASCII only, so non-ASCII text (Cyrillic, for
  example) is still matched case-sensitively there; MySQL and PostgreSQL fold
  per collation.
- Navigation beyond grouping resources (a navigation config file or a custom
  navigation callback)
- Builder DDL depends on the database: an `alter_column` migration fails on
  SQLite, which has no `ALTER COLUMN` (the diff and the SQL preview still
  work). Introspection and create-table/apply work on SQLite, MySQL and
  PostgreSQL.
- `unique`/`exists` are checked but a concurrent insert can still race past
  them (as in Laravel); put a unique index on the column
- Nested validation walks one level and database-backed rules do not run on
  nested values: a `nestedform`/`repeater` child's own children are not
  validated, and `unique`/`exists` inside a nested widget are skipped. The Go
  and PHP engines do the same - a child row's `unique` would need its own
  "except id", which the parent's `current_id` cannot stand in for.
- UI asset embedding: this adapter is a library, and `adapters/laravel-rust`
  has no `ui/dist` (the sync script targets the Go and PHP adapters only). A
  Laravel Rust application serves the built UI from `public/` through Vite
  (`laravel-vite-rust` reads the build manifest and renders the tags of the
  Inertia root view), so there is nothing to embed or serve here.
- CSV export resolves dotted column names against the decoded list record, and
  list records are flat table rows (no eager-loaded relations), so a column
  like `project.name` exports empty unless the table row itself carries nested
  JSON. The Go reference fills it from its (relation-aware) repository rows.

## Tests

```shell
cargo test
```

Unit tests cover schema parsing/validation/caching, query normalization,
form write filtering, nested field definitions, read-only defaults, the rule
engine, the relation library (page parsing, manager defaults, `sync` and
transactional attach), the Builder internals (type normalization, diff,
safe migration/create-table SQL, permission keys, file names, model stubs),
the action registry (lookup precedence, replacement, permission overrides,
panic capture), the reorder planner (all three body forms, permutation vs
renumbering, validation) and the CSV codec (formula neutralization, quoting,
parsing, export columns);
`tests/builder_routes.rs` boots the Builder on SQLite in memory and asserts
the page props (tables, resources, navigation), the introspection endpoints,
diff/migration JSON, create-table with and without apply, the DDL guard
(non-loopback `403`, loopback and `builder.apply` allowed), YAML resource
saving with loader reload, permission-key generation, the model endpoint and
that the whole Builder is absent outside dev mode;
`tests/admin_routes.rs` boots a Laravel application on
SQLite in memory and asserts the Inertia JSON of the admin pages and every
endpoint (create, validation `422`, read/write permission `403`, update,
delete, bulk delete, nested `nestedform`/`repeater` errors, read-only
defaults, upload and serve, upload permissions and disk selection,
active-content downloads, field-level upload checks (`accept`/`maxSize`),
mode-visible writes, empty-write `422`, empty permission keys, read-only and
password columns); `tests/relation_routes.rs` does the same for the relation
managers (pivot attached/available with `_pivot`, paging/search/cap, literal
and case-folded search, attach/detach/pivot update, transactional attach,
permissions, `hasOne`/`belongsTo`/`morphToMany`/`morphMany`/`morphTo`, create/
update/delete of related records, form-save relation sync and its rollback, and
the preloaded form props); `tests/action_routes.rs` covers the action endpoint
(dispatch and context, wildcard vs exact, unknown handler/record/resource,
`400`/`413` bodies, `manage` + `modelUpdate`, permission overrides, handler
errors and recovered panics, form bodies, and that the route neither shadows
the relation routes nor answers GET); `tests/reorder_routes.rs` covers
reordering (the three body forms, subset permutation, equal/NULL values,
validation and rollback, the disabled resource, permissions, the Inertia
redirect, a custom column and a missing column); `tests/importexport_routes.rs`
covers CSV export (selection, BOM, visible columns, formula neutralization,
opt-in and permissions) and import (multipart and raw bodies, whitelist,
validation errors, skipped rows, tab fields, permissions and the body cap);
`tests/rule_vectors.rs` runs the whole shared fixture
(`spec/rule-vectors.json`, 198 vectors) through the Rust rule engine.

The reference implementation is `../laravel-go`.
