# laravel-php adapter

**Phase 4, Partial.** A thin Laravel PHP adapter for the shared
[`spec/inertia-contract.ts`](../../spec/inertia-contract.ts): a universal,
schema-driven CRUD admin. The Go adapter (`../laravel-go`) is the reference
implementation; this adapter covers a subset of it.

## What exists

| Component                 | Responsibility                                                                                                                                                                                                                          |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `SchemaLoader`            | Load `admin/resources/*.yaml`, normalize October aliases, cache (dev mode re-scans), build navigation                                                                                                                                   |
| `AdminController`         | `index` / `create` / `edit` / `store` / `update` / `destroy` / `bulkDelete` / `upload`, rendering Inertia `ResourceIndex` / `ResourceForm`                                                                                              |
| `RelationController`      | `relationIndex` / `relationStore` / `relationUpdate` / `relationDestroy`: JSON `{attached, available}` endpoints for RelationManager form fields                                                                                        |
| `RelationRepository`      | Relation reads and writes on Laravel's query builder: pivot joins with `_pivot`, owner-scoped children, belongsTo/morphTo pairs, paging/search, transactional attaches                                                                  |
| `ReorderController`       | `POST {resource}/reorder` for `list.reorder`: October's three body forms, sort-value permutation or renumbering, one transactional write                                                                                                |
| `ActionController`        | `POST {resource}/{id}/actions/{handler}` for October `onXxx` buttons: dispatches a callable from `config('quaestor.actions')`, per-action model permission                                                                              |
| `ImportExportController`  | CSV `GET {resource}/export` and `POST {resource}/import` for `list.exportable` / `list.importable`: column whitelist, form validation, formula-injection neutralization, size/row caps                                                  |
| `PermissionMiddleware`    | Per-action string permission keys checked through Laravel's `Gate`                                                                                                                                                                      |
| `QueryBuilder`            | Whitelisted list reads through Laravel's query builder (driver-quoted identifiers, schema columns only, no `SELECT *`), parameterized filters/sorts; the same field whitelist for writes, with empty never-read widget defaults dropped |
| `Validation`              | Server-side subset of Laravel-style `rules` (`required`, `max`, `min`, `numeric`, `integer`, `boolean`, `email`, `in`, `not_in`)                                                                                                        |
| `AdminInstallCommand`     | `admin:install`: publish the UI tag and root view, scaffold `admin/resources/todos.yaml`                                                                                                                                                |
| `QuaestorServiceProvider` | Package registration (config, views, routes, publish tags, asset route, Inertia root view/share)                                                                                                                                        |

Configuration lives in `config/quaestor.php` and is publishable with
`vendor:publish --tag=quaestor-config`: `resources_path`, `base_url` (default
`/admin`), `assets_url` (default `/_quaestor/assets`), `root_view` (default
`quaestor::app`), `middleware` (route group, default `['web']`),
`uploads.disk` / `uploads.disks` / `uploads.max_kb` / `uploads.mimes` and
`actions` (the `onXxx` handler registry, see [Record actions](#record-actions)).

## What is not implemented

- **No authentication.** The admin routes run in the configurable
  `middleware` group (default `web`); add `auth` (and your own permission
  middleware) in production.
- **No `ExtendForm` / `ExtendList` (or save/validation) hooks.** The Go
  adapter's hook surface is not ported; the only extension point is the
  `onXxx` action registry (see [Record actions](#record-actions)).
- **No validation against `spec/resource.schema.json`.** `SchemaLoader` only
  checks that `resource`, `table` and `label` are present and that
  `resource`/`table` are valid identifiers. The full JSON schema is not
  enforced.
- **No relation synchronization in form saving.** Multiple relation fields
  are not written by `store`/`update`; manage them through the
  RelationManager endpoints (see [Relation managers](#relation-managers)).
- **No Builder.** In `local`/`development` a dev-only `GET {base}/builder`
  route renders an empty `Builder` page (`tables: []`); it has no backing
  functionality.
- **No Vite integration.** The package serves its prebuilt UI bundle from the
  asset route. An app that builds the UI itself (Vite in development) must
  override the root view - see [Root view](#root-view).
- **No authorized download route for private upload disks.** Only public
  disks get a direct `url`; private paths must be streamed by the host app.

## Routes

`QuaestorServiceProvider` registers the routes itself (no per-resource
controllers), all under `config('quaestor.base_url')` in the middleware group
from `quaestor.middleware` (default `['web']`; add `auth` in production).
Static URIs are registered **before** the `{resource}` wildcard - Laravel
matches in registration order, so `POST upload` and `GET builder` would
otherwise be swallowed by `POST {resource}` / `GET {resource}`. The wildcard
is additionally constrained to `[A-Za-z_][A-Za-z0-9_]*`, the same names
`SchemaLoader` accepts.

The same ordering keeps the Go-parity endpoints unambiguous:
`POST {resource}/reorder`, `GET {resource}/export` and `POST {resource}/import`
are 2-segment routes next to `POST {resource}/bulk-delete`, and
`POST {resource}/{id}/actions/{handler}` is 4 segments - the relation routes
are 3 segments (GET/POST) or 4 for other verbs, so nothing shadows anything.
The `{handler}` segment is constrained to an identifier.

`GET {assets_url}/{path}` (default `/_quaestor/assets/{path}`) serves files
from `ui/dist` only: both the root and the requested path are `realpath`'d and
the result must stay inside the root, so `..` traversal, absolute paths,
directories and missing files all return 404. The assets are public static
files (the same bundle `vendor:publish` would copy to `public/vendor`), so the
route deliberately stays outside the `web` group: it carries no authorization,
and sessions, cookies and CSRF tokens add nothing for a GET-only static file
handler.

## Relation managers

A form field of `type: relation` with a `relationManager` block gets October
style relation management, mirroring the Go adapter. The UI talks to these
JSON endpoints directly (not through Inertia); `{relation}` is the field name:

| Method | URI                                      | Permissions              |
| ------ | ---------------------------------------- | ------------------------ |
| GET    | `{resource}/{id}/{relation}`             | `manage`                 |
| POST   | `{resource}/{id}/{relation}`             | `manage` + `modelCreate` |
| PUT    | `{resource}/{id}/{relation}/{relatedId}` | `manage` + `modelUpdate` |
| DELETE | `{resource}/{id}/{relation}/{relatedId}` | `manage` + `modelDelete` |

`GET` returns `{attached: [...], available: [...]}` (available is empty for
non-pivot kinds). `page` / `perPage` page both lists with one offset
(default 50, capped at 200) and `q` filters available options by a
case-insensitive substring of their label or value.

Supported relation kinds: `belongsToMany` and `morphToMany` (pivot join, pivot
fields returned as `_pivot`), `hasMany`, `hasOne`, `morphMany` (children by FK
and morph type), `belongsTo` and `morphTo` (the owner's FK / polymorphic pair).
`POST` attaches ids (`{attach: ["1","2"], pivot: {...}}`) or creates a related
record (`{data: {...}}`); `PUT` updates pivot columns (`{pivot: {...}}`) or the
related record (`{data: {...}}`); `DELETE` detaches a pivot row or removes the
owned related record. Attach loops, pivot writes and deletes run in a
transaction. `allowCreate: false` / `allowDetach: false` are enforced
server-side (403), not just hidden in the UI.

On the edit page the form props carry `relationManagers`: the `{attached,
available}` data of every relation field, keyed by field name, so the widget
opens without a round trip. An unknown resource or relation is a 404, a
malformed payload a 400.

## Reordering

A resource with `list.reorder: true` (and optionally `list.reorderColumn`,
default `sort_order`) gets October-style up/down controls; the list engine
posts the new id order to `POST {resource}/reorder`. The endpoint accepts the
same three body forms as the Go adapter - `{ids}`, `{record_ids, sort_orders}`
and `{id, position}` - and answers `{"ok": true, "ids": [...]}` (or redirects
an Inertia request back to the list with a flash).

The `ids` form permutes the records' current sort values (records on other
pages keep theirs); duplicated or NULL values trigger a renumbering of the
whole table along the desired order instead of a no-op. The read runs inside
the write transaction and locks the rows on Postgres/MySQL (`lockForUpdate()`
is a no-op on SQLite), so two administrators cannot plan from the same
snapshot. A malformed body or an out-of-range position is a 400, an unknown id
a 404, a missing permission a 403. Routes require `manage` + `modelUpdate`.
See [Lists → Reordering records](../../docs-site/list.md#reordering-records)
for the protocol.

## Record actions

October `onXxx` buttons (`attributes.data-request: onSave`) post to
`POST {resource}/{id}/actions/{handler}`. Handlers are app code, registered in
`config/quaestor.actions`:

```php
'actions' => [
    'todos.onSave' => [\App\Quaestor\Actions\SaveTodo::class, 'handle'],
    '*.onCheck' => \App\Quaestor\Actions\CheckDevice::class, // invokable
    'todos.onDelete' => [
        'handler' => [\App\Quaestor\Actions\DeleteTodo::class, 'handle'],
        'permission' => 'modelDelete', // a resource slot, a Gate ability, or ''
    ],
],
```

A handler receives an `ActionContext` (`resource` schema, `id`, decoded
`data`, `request`, found `record`) and may return an array with `data`,
`redirect` and `flash` keys, merged into the envelope
`{ok, handler, data?, redirect?, flash?}`. The route requires `manage`; the
handler also requires the resource's `modelUpdate` key unless the entry
overrides it. An unknown handler is a 404, a throwing one a logged 500. Use
class callables in production: `config:cache` cannot serialize closures.

## Import & export

`list.exportable: true` adds `GET {resource}/export`: the current list
selection (search/sort/filters) as UTF-8 CSV with a BOM, using the visible
`list.columns` (or the first row's sorted keys), up to 10 000 rows.
`list.importable: true` adds `POST {resource}/import`, which accepts a CSV as a
multipart `file` or a raw body, whitelists header columns against the writable
form fields, validates every row with the form rules and inserts it, and
answers `{imported, skipped, errors?}` (at most 20 errors). Requests are capped
at 10 MiB and 10 000 rows; formula-like cells are neutralized on export.
Export requires `view` (+ `modelView`), import `manage` (+ `modelCreate`).
See [Lists → Import & export](../../docs-site/list.md#import-export).

## Root view

The package ships `resources/views/app.blade.php` as the Inertia root view and
registers it as `quaestor::app`:

```blade
@inertiaHead
<link rel="stylesheet" href="{{ \Quaestor\LaravelPhp\QuaestorServiceProvider::assetUrl('style.css') }}">
...
@inertia
<script type="module" src="{{ \Quaestor\LaravelPhp\QuaestorServiceProvider::assetUrl('quaestor-ui.js') }}"></script>
```

The provider calls `Inertia::setRootView(config('quaestor.root_view'))` at boot,
but `inertia-laravel` v3's middleware sets the root view again on every request
from `HandleInertiaRequests`. To actually use the package shell, set the same
value there:

```php
// app/Http/Middleware/HandleInertiaRequests.php
protected $rootView = 'quaestor::app';
```

Overrides, in order of preference:

- `vendor:publish --tag=quaestor-views` copies the view to
  `resources/views/vendor/quaestor/app.blade.php`; Laravel's view finder prefers
  it over the package copy. `admin:install` publishes it without `--force`, so
  your edits survive reinstall.
- set `root_view` in `config/quaestor.php` (and in the middleware) to your own
  view. This is the path for Vite: your view can use `@vite` in development and
  the package asset route in production.

## Install

```json
{ "require": { "quaestor/laravel-php": "*" } }
```

```bash
composer install
php artisan vendor:publish --tag=quaestor-config   # optional: own the config copy
php artisan admin:install                          # publishes assets + views, scaffolds admin/resources
# optional, if you want to customize the root view in place:
php artisan vendor:publish --tag=quaestor-views
```

`admin:install` refreshes the published UI bundle (`public/vendor/quaestor`),
publishes the root view when it is missing, and writes
`admin/resources/todos.yaml` when that file does not exist yet. The UI is
served from the package itself at `/_quaestor/assets` (or `assets_url`); set
the root view in your Inertia middleware (see [Root view](#root-view)) and add
`auth` to the route group before exposing the admin.

## Permissions

`PermissionMiddleware` resolves the resource from the `{resource}` route
segment, or from `?resource=` for upload-style routes that have none.

- A resource with no declared key for the action is allowed (the app has not
  opted into that permission).
- A declared key goes through Laravel's `Gate`; an unknown ability or a Gate
  that cannot answer is denied, never allowed.
- `index` requires both `view` and the October `modelView` key, mirroring the
  Go adapter's `RequireView(RequireModel("view"))`.
- A resource's `requiredPermissions` list is enforced on every guarded action
  before the action key.
- Page props also carry `permissions`: the declared keys the Gate grants, so
  the UI can hide per-item controls. These `can*` props are hints only.
- Upload-style routes with no `?resource=` are denied (fail closed) when a
  Gate is configured; only an app without any checker keeps the open
  behavior. This mirrors the Go adapter's `authorizeUpload`.
- Write routes stack the `manage` guard with the October `model*` key:
  `create` and `store` require `modelCreate`, `edit` and `update`
  (PUT/PATCH) `modelUpdate`, `destroy` and `bulk-delete` `modelDelete` - the
  same wrapping as the Go adapter's `RequireManage(RequireModel(...))`.
  Relation endpoints follow the same rule: `GET {id}/{relation}` needs
  `manage`, `POST` adds `modelCreate`, `PUT` `modelUpdate` and `DELETE`
  `modelDelete`. `canCreate` / `canUpdate` / `canDelete` in the Inertia props
  only hide UI controls; the route is the server-side guard.

## Uploads

`POST {base}/upload` accepts a multipart `file` (and an optional `disk`) and
validates it against `uploads.max_kb` and the `uploads.mimes` extension
allowlist. When `uploads.disks` is set, the requested disk must be in that
allowlist; otherwise it is checked against `filesystems.disks` (the previous
behavior). Unknown disks are a 422. The response contains `path` and `disk`;
`url` is added only for public disks. Keep active types (SVG/HTML) off the
allowlist when the disk is public.

## Inertia props

Every page carries `contractVersion` as a page prop, and the provider also
shares it globally with `Inertia::share` when Inertia is installed. Flash
messages are read from the shared `flash` prop: the adapter redirects with
`->with('success', ...)`, so the host app's `HandleInertiaRequests` middleware
must share `flash` (`success` / `error`) from the session or save/delete
messages never reach the UI.

List and edit reads select only the columns the schema describes - `id`,
`list.columns` and form fields. A table column the schema does not mention
(`password`, `remember_token`, `api_token`, ...) never reaches the props:
Eloquent-style `$hidden` does not apply to the query builder, so the column
whitelist is the protection. Reads go through `DB::table()`, so the database
driver's grammar quotes identifiers (MySQL backticks, Postgres/SQLite double
quotes) and filter/search values stay bindings. The query builder's `get()`
returns a `Collection`; the controller maps it before building the props.

A schema entry is only read when it names a real column and the form can show
the value:

- layout and static widgets (`section`, `partial`, `hint`, `html`, `markup`,
  `button`), attachments (`attach`, `attachOne`, `attachMany`) and `media`
  have no column of their own;
- a relation field is read only when its name is the FK column
  (`project_id: { type: relation }`); a relation named after the relation
  (`author`) and a multiple relation have no single column - this adapter
  loads no relations;
- `password` inputs and `hidden` fields/inputs are secrets and are never
  prefilled (a non-empty value is still written);
- list entries of type `partial` render a template; `html` and `custom` are
  render hints over a value and stay columns; `column: false` excludes an
  entry explicitly.

Writes use the same field whitelist (`QueryBuilder::writeValues`). The form UI
builds a default for every field (`""` for text-like widgets), so an untouched
never-read input is submitted empty. An empty value of a field the form cannot
read back is dropped instead of overwriting the stored FK, password or token;
non-empty values are written, `null` clears a relation, and a readable column
still accepts `""` (clearing a text value is a real edit).

## Tests

The tests are ad-hoc assert scripts (no PHPUnit); run them with assertions
enabled:

```bash
php -d zend.assertions=1 tests/SchemaLoaderTest.php
php -d zend.assertions=1 tests/PermissionMiddlewareTest.php
php -d zend.assertions=1 tests/QueryBuilderTest.php
php -d zend.assertions=1 tests/RoutingTest.php
php -d zend.assertions=1 tests/AssetServingTest.php
php -d zend.assertions=1 tests/ContractTest.php
php -d zend.assertions=1 tests/RuleVectorsTest.php
php -d zend.assertions=1 tests/ValidationDatabaseTest.php
php -d zend.assertions=1 tests/AdminControllerTest.php
php -d zend.assertions=1 tests/AdminInstallCommandTest.php
php -d zend.assertions=1 tests/ServiceProviderTest.php
```

`symfony/yaml` is a required dependency (`SchemaLoader` parses YAML with it);
`SchemaLoaderTest` only skips its YAML parsing section when `vendor/` is not
installed. The assert scripts rely on `tests/FrameworkShim.php`, so run them
in a vendor-less checkout: with `vendor/` installed the real Laravel classes
hide the shim's recording facades and several scripts fatal. CI runs them
before `composer install`.

### Integration tests (Testbench + PHPUnit)

`tests/Integration` holds real-framework tests on
[Orchestra Testbench](https://packages.tools/testbench/) - the package boots
in a full Laravel app (routes, views, publish tags, Inertia, sqlite):

```bash
composer install
vendor/bin/phpunit        # or: composer test
```

The CI matrix runs them against Laravel 12 (PHP 8.2, Testbench 10) and
Laravel 13 (PHP 8.3, Testbench 11); `composer.json` accepts both. Test
resources live in `tests/fixtures/resources` and stand in for the host app's
`admin/resources`.

The served UI bundle in `ui/dist` is generated, not hand-written: from the
repository root run `node scripts/sync-ui-assets.mjs --target=php` after
`npm run build:ui`, and `--check` to verify it is current.
