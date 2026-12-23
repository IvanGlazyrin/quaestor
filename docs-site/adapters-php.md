---
title: PHP adapter
keywords: Laravel PHP admin panel adapter, Inertia PHP
description: The Laravel PHP adapter for Quaestor - components, installation and
  current status.
---

# PHP adapter

`adapters/laravel-php` - a Laravel package (`quaestor/laravel-php`) that
implements the same `spec/inertia-contract.ts` as the Go adapter.

## What exists

| Component                 | Responsibility                                                                                           |
| ------------------------- | -------------------------------------------------------------------------------------------------------- |
| `SchemaLoader`            | load `admin/resources/*.yaml`, validate + normalize, build navigation                                    |
| `AdminController`         | index / create / edit / store / update / destroy / bulk delete / upload                                  |
| `RelationController`      | RelationManager JSON endpoints: attached + available, attach, pivot update, detach                       |
| `RelationRepository`      | relation reads/writes through Laravel's query builder (pivot joins, owner scopes, transactions)          |
| `ReorderController`       | `POST {resource}/reorder`: October's three body forms, sort-value permutation/renumbering, transactional |
| `ActionController`        | `POST {resource}/{id}/actions/{handler}`: the `onXxx` registry from `config('quaestor.actions')`         |
| `ImportExportController`  | CSV `GET {resource}/export` / `POST {resource}/import`: whitelist, validation, injection guard, caps     |
| `PermissionMiddleware`    | string-permission checks per action                                                                      |
| `QueryBuilder`            | whitelisted, parameterized queries through Laravel's query builder                                       |
| `Validation`              | Laravel-style rules from YAML, incl. `unique`/`exists` in nested rows                                    |
| `AdminInstallCommand`     | scaffold resources / publish UI + views                                                                  |
| `QuaestorServiceProvider` | package registration (config + views + routes + publish tags + assets)                                   |

Configuration lives in `config/quaestor.php`.

## Configuration

The service provider merges the package config, so an app-level copy overrides
it (`vendor:publish --tag=quaestor-config`). The whole file today:

```php
<?php

return [
    'resources_path' => base_path('admin/resources'),
    'base_url' => '/admin',
    // Where the bundled UI is served (GET {assets_url}/{path}) and loaded from.
    'assets_url' => '/_quaestor/assets',
    // Inertia root view; the package ships quaestor::app. See "Root view".
    'root_view' => 'quaestor::app',
    // Route middleware group. Add 'auth' (and your permission middleware)
    // for production - the adapter ships no authentication.
    'middleware' => ['web'],
    'uploads' => [
        'disk' => 'public',
        // null = every disk in filesystems.disks; a list restricts uploads.
        'disks' => null,
        'max_kb' => 10240,
        'mimes' => ['jpg', 'jpeg', 'png', 'gif', 'webp', 'pdf', 'txt', 'csv'],
    ],
    // October onXxx handlers: "{resource}.{handler}" (or "*.{handler}").
    'actions' => [
        // 'todos.onSave' => [\App\Quaestor\Actions\SaveTodo::class, 'handle'],
        // 'todos.onDelete' => ['handler' => ..., 'permission' => 'modelDelete'],
    ],
];
```

`resources_path` is the YAML resource directory; `base_url` is the route
prefix; `assets_url` is the base path of the bundled UI; `root_view` is the
Inertia shell (see below); `middleware` is the route group (default
`['web']`, add `auth` in production); `uploads` caps upload size, extensions
and disks (see below); `actions` registers the `onXxx` handlers (see
[Record actions](#record-actions)). In `local` / `development` the
`SchemaLoader` runs in dev mode and the Builder route is registered.

## Routes and controller

`QuaestorServiceProvider` registers the routes itself - there are no
per-resource controllers:

```php
Route::middleware(config('quaestor.middleware', ['web']))->prefix(config('quaestor.base_url', '/admin'))->group(function () {
    Route::get('{resource}', [AdminController::class, 'index'])
        ->middleware([PermissionMiddleware::class . ':view', PermissionMiddleware::class . ':modelView']);
    Route::get('{resource}/create', [AdminController::class, 'create'])
        ->middleware([PermissionMiddleware::class . ':manage', PermissionMiddleware::class . ':modelCreate']);
    Route::get('{resource}/{id}/edit', [AdminController::class, 'edit'])
        ->middleware([PermissionMiddleware::class . ':manage', PermissionMiddleware::class . ':modelUpdate']);
    Route::post('{resource}', [AdminController::class, 'store'])
        ->middleware([PermissionMiddleware::class . ':manage', PermissionMiddleware::class . ':modelCreate']);
    // PUT/PATCH {resource}/{id}, DELETE {resource}/{id},
    // POST {resource}/bulk-delete - "manage" plus the matching model* guard;
    // POST upload - "manage" only

    // Go-parity endpoints:
    Route::post('{resource}/reorder', [ReorderController::class, 'reorder'])
        ->middleware([PermissionMiddleware::class . ':manage', PermissionMiddleware::class . ':modelUpdate']);
    Route::get('{resource}/export', [ImportExportController::class, 'export'])
        ->middleware([PermissionMiddleware::class . ':view', PermissionMiddleware::class . ':modelView']);
    Route::post('{resource}/import', [ImportExportController::class, 'import'])
        ->middleware([PermissionMiddleware::class . ':manage', PermissionMiddleware::class . ':modelCreate']);
    Route::post('{resource}/{id}/actions/{handler}', [ActionController::class, 'run'])
        ->middleware([PermissionMiddleware::class . ':manage'])
        ->where('handler', '[A-Za-z_][A-Za-z0-9_]*');

    // RelationManager endpoints ({relation} is the form field name):
    Route::get('{resource}/{id}/{relation}', [RelationController::class, 'relationIndex'])
        ->middleware([PermissionMiddleware::class . ':manage']);
    // POST   {resource}/{id}/{relation}               - manage + modelCreate
    // PUT    {resource}/{id}/{relation}/{relatedId}   - manage + modelUpdate
    // DELETE {resource}/{id}/{relation}/{relatedId}   - manage + modelDelete
});
```

`{relation}` is constrained to an identifier (`[A-Za-z_][A-Za-z0-9_]*`, the
field-name grammar) and `{relatedId}` to `[A-Za-z0-9_.\-]+` - numeric primary
keys are the common case, which the resource-name pattern would reject. The
static `GET {resource}/{id}/edit` route is registered before the relation
wildcard, so it keeps winning.

`PermissionMiddleware` allows an action whose resource declares no permission
key, and checks a declared key through Laravel's `Gate`. A Gate error denies
the request (it never fails open). A resource's `requiredPermissions` list is
enforced on every guarded action, and `index` additionally requires
`modelView` (mirroring the Go adapter's `RequireView(RequireModel("view"))`).
Upload routes have no `{resource}` segment, so the UI scopes them with
`?resource=` and the middleware resolves that query parameter instead.

Each action resolves the resource from YAML and renders an Inertia page. The
list action is the whole pipeline in miniature:

```php
// AdminController::index - the list pipeline in miniature
$res = $this->resource($resource);
// Query values are untrusted: arrays are cast, filters whitelisted,
// perPage capped at 500 and page kept >= 1.
$q = QueryBuilder::parseListQuery($res, is_array($r->query()) ? $r->query() : []);

// Reads go through the Laravel query builder: the driver grammar quotes
// identifiers (MySQL backticks, Postgres/SQLite double quotes), values are
// bindings, and only schema columns are selected (never SELECT *).
$built = QueryBuilder::select($res, $q);
// Builder::get() returns a Collection, never an array: map() it (array_map()
// would be a TypeError on a real Laravel app) and decode JSON columns.
$records = $built['rows']->get()
    ->map(fn ($x) => QueryBuilder::decodeRecord($res, (array) $x))->all();
$total = (int) $built['count']->count();

return Inertia::render('ResourceIndex', [
    'resource' => $res,
    'records' => [                       // paginator envelope
        'data' => $records,
        'total' => $total,
        'perPage' => $q['perPage'],
        'currentPage' => $q['page'],
        'lastPage' => max(1, (int) ceil($total / max(1, $q['perPage']))),
        'from' => $total ? (($q['page'] - 1) * $q['perPage'] + 1) : 0,
        'to' => min($total, $q['page'] * $q['perPage']),
    ],
    'query' => $q,
    'baseUrl' => $this->baseUrl() . '/' . $res['resource'],
    'navigation' => $this->navigation($r),   // filtered by the real Gate
    'permissions' => PermissionMiddleware::granted($res),
    'canManage' => $this->canManage($res),
    // canView = view && modelView; canCreate/canUpdate/canDelete = manage && model*
]);
```

The selected columns are exactly the schema's: `id`, `list.columns` and form
fields. Entries that are not plain table columns are skipped:

- dotted relation names and invalid identifiers;
- non-data widgets: `section`, `partial`, `hint`, `html`, `markup`, `button`,
  `attach`, `attachOne`, `attachMany`, `media`;
- relation fields unless the field name is the FK column itself
  (`project_id: { type: relation }`): a relation named after the relation
  (`author`) or a multiple relation has no single column, and this adapter
  loads no relations;
- list columns of type `partial` (a template, not a column) and relation list
  columns not named `<name>_id`; `html` and `custom` are render hints over a
  value and stay columns, and `column: false` excludes an entry explicitly;
- secrets: `password` inputs and `hidden` fields/inputs are never read back.

A table column the schema does not describe - `password`, `remember_token`,
`api_token` - never reaches the Inertia props either, which matters because
Eloquent's `$hidden` does not apply to query-builder rows.

Writes share that whitelist. Since the form UI defaults every field, an
untouched never-read input (password, hidden token, relation) is submitted as
`""`; an empty value of a field the form cannot read back is dropped rather
than overwriting the stored value. Non-empty values are written, `null`
clears a relation, and a readable column still accepts `""` as a real edit.

::: warning Fields read by list conditions and avatar fallbacks
The UI evaluates a column's October `conditions` against record fields, and an
`avatar` column falls back to `record.name`, `record.title` or `record.label`.
Such a field is only available when it is selected, so a condition on a
non-selected field sees `undefined` (the cell may hide) and an avatar without
a name shows `?`. Until the list engine requests referenced fields itself,
declare them as (possibly `invisible: true`) `list.columns` or form fields.
:::

## Relation managers

A form field of `type: relation` with a `relationManager` block gets relation management in the UI. The widget talks to JSON endpoints (not Inertia), with `{relation}` = field name and `{relatedId}` = the addressed record id:

```text
GET    {base}/{resource}/{id}/{relation}                -> { attached, available }
POST   {base}/{resource}/{id}/{relation}                -> attach ids / create related
PUT    {base}/{resource}/{id}/{relation}/{relatedId}    -> pivot / related update
DELETE {base}/{resource}/{id}/{relation}/{relatedId}    -> detach / remove related
```

What it supports, mirroring the Go adapter's `relation_repository.go`:

- **Kinds:** `belongsToMany` / `morphToMany` (pivot `JOIN`; pivot fields are returned inside `_pivot`), `hasMany` / `hasOne` / `morphMany` (children by FK and morph type), `belongsTo` / `morphTo` (the owner's FK / polymorphic pair).
- **Paging and search:** `page` / `perPage` page attached and available with one offset; the default is 50 rows, `perPage` is capped at 200. `q` filters available options by a case-insensitive substring of label or value (parameterized `LIKE ... ESCAPE '!'`).
- **Writes:** `POST {attach: [...], pivot: {...}}` attaches, `POST {data: {...}}` creates a related record, `PUT {pivot: {...}}` updates pivot columns of an attached row, `PUT {data: {...}}` updates the related record, `DELETE` detaches a pivot row or removes an owned child. Attach loops, pivot writes and deletes run in one transaction; a failed write is a 400.
- **Permissions:** `GET` requires `manage`; `POST` adds `modelCreate`, `PUT` `modelUpdate`, `DELETE` `modelDelete` - the same route guards as the Go reference. `allowCreate: false` / `allowDetach: false` are enforced server-side with a 403.
- **Props:** on the edit page `relationManagers` carries `{attached, available}` for every relation field, keyed by field name, so the widget opens without an extra request. Query errors degrade to empty lists, like Go.
- **Errors:** unknown resource or relation 404; malformed payload 400; missing permission 403.

Pivot values of structured fields (repeater, taglist, ...) are stored as JSON text and decoded on read, the same as record columns. A table or column named by the relation metadata must be a valid identifier; otherwise the request fails instead of reaching SQL.

## Reordering

`list.reorder: true` (plus an optional `list.reorderColumn`, default
`sort_order`) makes the list's up/down controls post the new id order to
`POST {base}/{resource}/reorder`. The `SchemaLoader` keeps both keys and
rejects a `reorderColumn` that is not an identifier at load time, like the Go
loader; whether it is a real table column is checked on the request (the
loader has no database access) - a missing column answers `500` before any SQL
with it runs.

The endpoint is the port of the Go adapter's `reorder.go` and accepts the same
bodies - `{"ids": [...]}`, October's
`{"record_ids": [...], "sort_orders": [...]}` and `{"id": 7, "position": 3}` -
with the same semantics:

- `ids` permutes the listed records' current sort values, so records on other
  pages keep theirs; when values are duplicated or NULL the table is
  renumbered along the desired order instead of a no-op permutation.
- `record_ids`/`sort_orders` writes the posted values as-is.
- `id`/`position` moves one record to the absolute 1-based rank.
- The read (`SELECT id, {column} ... ORDER BY {column}, id FOR UPDATE` on
  Postgres/MySQL; `lockForUpdate()` is a no-op on SQLite) and all writes run in
  one transaction: a failure rolls the order back.
- Answers `{"ok": true, "ids": [...]}`; an Inertia request is redirected to the
  list with a flash instead. Errors answer `{"ok": false, "error": "..."}`:
  `400` malformed body / resource without `list.reorder` / out-of-range
  position, `404` unknown id, `413` body over 8 MiB.
- The route requires `manage` + `modelUpdate`.

The full protocol is shared with the other adapters and documented in
[Lists → Reordering records](/list#reordering-records).

## Record actions

October `onXxx` buttons (`attributes.data-request: onSave`) post to
`POST {base}/{resource}/{id}/actions/{handler}`. In Laravel the handler
registry is config, not a hook object:

```php
// config/quaestor.php
'actions' => [
    'todos.onSave' => [\App\Quaestor\Actions\SaveTodo::class, 'handle'],
    '*.onCheck' => \App\Quaestor\Actions\CheckDevice::class, // invokable
    'todos.onDelete' => [
        'handler' => [\App\Quaestor\Actions\DeleteTodo::class, 'handle'],
        'permission' => 'modelDelete', // a resource slot, a Gate ability, or ''
    ],
],
```

A handler is any callable addressed by `{resource}.{handler}`; the `*`
fallback answers when no exact entry exists. Use class callables in
production: `config:cache` cannot serialize closures. It receives an
`ActionContext` (`resource` schema, `id`, decoded `data`, `request`, the found
`record`) and may return an array with `data`, `redirect` and `flash` keys,
merged into the envelope:

```json
{
  "ok": true,
  "handler": "onSave",
  "data": { "serial": "SN-9" },
  "redirect": "/admin/todos",
  "flash": { "type": "success", "message": "Saved" }
}
```

The route requires `manage`; the handler additionally requires the resource's
`modelUpdate` key unless the entry sets `permission`. An unknown handler is a
`404`, a malformed body a `400`, a throwing handler a logged `500` (the
message reaches the client only with `app.debug`), and a missing record a
`404` before the handler runs. Shared documentation:
[Customization → Record actions](/customization#record-actions-october-onxxx).

## Import & export

Opt in per resource with `list.exportable` / `list.importable`:

- `GET {base}/{resource}/export` renders the current list selection
  (search/sort/filters) as UTF-8 CSV with a BOM, using the visible
  `list.columns` (or the first row's sorted keys), up to 10 000 rows. The
  route requires `view` + `modelView`.
- `POST {base}/{resource}/import` accepts a CSV as the multipart field `file`
  or as a raw body, matches header columns against the writable form fields
  (`QueryBuilder::safeColumns`), validates each row with the form rules and
  inserts it through the same whitelist as `store`. It answers
  `{ "imported": n, "skipped": n, "errors": [...] }` (at most 20 errors). The
  route requires `manage` + `modelCreate`.
- Caps: 10 MiB and 10 000 rows per import (`413` when the body is too large).
- Formula-like cells (`=`, `+`, `-`, `@`, `|`, `%`, tab/CR prefixes) are
  neutralized with a leading apostrophe on export to prevent spreadsheet
  formula injection.

```bash
curl -o todos.csv "http://localhost:8000/admin/todos/export?search=open"
curl -F "file=@todos.csv" http://localhost:8000/admin/todos/import
```

Shared documentation: [Lists → Import & export](/list#import-export).

## Root view and assets

Besides the admin routes, the provider registers a public static-file route:

```text
GET {assets_url}/{path}   ->   ui/dist   (default /_quaestor/assets)
```

It serves only files inside the shipped `ui/dist` (the same served subset the
Go adapter embeds): the app bundle, the stylesheet and the fonts it references.
Both the root and the requested path are `realpath`'d, so `..` traversal,
absolute paths, directories and missing files are 404s. The route is outside
the `web` group on purpose - it is a GET-only handler of public files and needs
no session, cookies or CSRF token.

The package ships the Inertia root view `resources/views/app.blade.php`
(namespace `quaestor`) and points `Inertia::setRootView()` at
`config('quaestor.root_view')` (default `quaestor::app`) on boot. The view
renders `@inertiaHead` / `@inertia` and loads the stylesheet and app bundle
through `QuaestorServiceProvider::assetUrl('style.css')` /
`assetUrl('quaestor-ui.js')`.

`inertia-laravel` v3 sets the root view again on every request from
`HandleInertiaRequests`, so set it there as well:

```php
// app/Http/Middleware/HandleInertiaRequests.php
protected $rootView = 'quaestor::app';
```

Ways to override the shell:

- `php artisan vendor:publish --tag=quaestor-views` copies it to
  `resources/views/vendor/quaestor/app.blade.php` (Laravel prefers that copy);
  `admin:install` publishes it without `--force`, so edits survive reinstall.
- Set `root_view` in `config/quaestor.php` (and in the middleware) to your own
  view. This is the Vite path: your view can use `@vite` in development and
  the package asset route in production.

## Uploads

`POST {base}/upload` accepts a multipart `file` (plus an optional `disk`) and
validates it against the `uploads` config: `max_kb` size cap and the `mimes`
extension allowlist. The requested disk must be in `uploads.disks` when that
allowlist is set, otherwise it is checked against `filesystems.disks` (the
previous behavior); unknown disks are a 422. The file is stored under `admin/`
on the requested disk (default `uploads.disk`). When the request carries
`?resource=<name>` (the UI does), the route middleware enforces that
resource's `manage` permission.

The response always contains `path` and `disk`; `url` is included **only** for
public disks (`public`, or a disk with `visibility: public`). A private disk
path has to be streamed by the host app behind its own authorization - the
adapter does not ship such a route yet. Uploads are therefore as safe as the
disk you configure: keep SVG/HTML off the allowlist when the disk is public.

## Install

```json
{ "require": { "quaestor/laravel-php": "*" } }
```

```bash
composer install
php artisan vendor:publish --tag=quaestor-config   # optional: own the config copy
php artisan admin:install                          # publishes assets + views, scaffolds admin/resources
# optional, to customize the root view in place:
php artisan vendor:publish --tag=quaestor-views
```

`admin:install` refreshes `public/vendor/quaestor` from the shipped UI bundle,
publishes the root view when it is missing (never overwriting your edits),
and writes `admin/resources/todos.yaml` if that file does not exist. The UI
itself is served by the package at `/_quaestor/assets` (`assets_url`); set the
root view in your Inertia middleware and add `auth` to the route group before
exposing the admin (see above).

The package requires PHP `^8.2`, `illuminate/support ^12 || ^13`,
`inertiajs/inertia-laravel ^3` and `symfony/yaml ^7.4 || ^8`.

## Status

Partial. It does not yet reach Go-adapter parity:

- no authentication middleware is shipped: the route group is configurable
  (`middleware`), add `auth` in production;
- no relation synchronization in form saving: multiple relation fields are
  managed through the RelationManager endpoints, not written by `store`/`update`;
- no Builder;
- no Vite integration - the package serves its prebuilt bundle; a Vite app
  overrides the root view (see above);
- no VitePress-documented widget previews;
- uploads are size/extension limited, but private-disk files have no
  authorized download route yet (public disks are served directly).

The Go adapter remains the reference implementation. Track the shared
contract in the [Quaestor repository](https://github.com/IvanGlazyrin/quaestor)
(`spec/inertia-contract.ts`).
