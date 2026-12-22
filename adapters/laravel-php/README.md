# laravel-php adapter

**Phase 4, Partial.** A thin Laravel PHP adapter for the shared
[`spec/inertia-contract.ts`](../../spec/inertia-contract.ts): a universal,
schema-driven CRUD admin. The Go adapter (`../laravel-go`) is the reference
implementation; this adapter covers a subset of it.

## What exists

| Component                 | Responsibility                                                                                                                             |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `SchemaLoader`            | Load `admin/resources/*.yaml`, normalize October aliases, cache (dev mode re-scans), build navigation                                      |
| `AdminController`         | `index` / `create` / `edit` / `store` / `update` / `destroy` / `bulkDelete` / `upload`, rendering Inertia `ResourceIndex` / `ResourceForm` |
| `PermissionMiddleware`    | Per-action string permission keys checked through Laravel's `Gate`                                                                         |
| `QueryBuilder`            | Whitelisted, parameterized list queries; write columns come from form fields minus read-only/disabled ones                                 |
| `Validation`              | Server-side subset of Laravel-style `rules` (`required`, `max`, `min`, `numeric`, `integer`, `boolean`, `email`, `in`, `not_in`)           |
| `AdminInstallCommand`     | `admin:install`: publish the UI tag and scaffold `admin/resources/todos.yaml`                                                              |
| `QuaestorServiceProvider` | Package registration (config, routes, publish tag, asset route)                                                                            |

Configuration lives in `config/quaestor.php` and is publishable with
`vendor:publish --tag=quaestor-config`: `resources_path`, `base_url` (default
`/admin`), `middleware` (route group, default `['web']`) and `uploads.disk` /
`uploads.disks` / `uploads.max_kb` / `uploads.mimes`.

## What is not implemented

- **No authentication.** The admin routes run in the configurable
  `middleware` group (default `web`); add `auth` (and your own permission
  middleware) in production.
- **No `ExtendForm` / `ExtendList` hooks.** The Go adapter has hooks; this
  adapter has none.
- **No validation against `spec/resource.schema.json`.** `SchemaLoader` only
  checks that `resource`, `table` and `label` are present and that
  `resource`/`table` are valid identifiers. The full JSON schema is not
  enforced.
- **No RelationManager / relation endpoints, no relation synchronization.**
- **No Builder.** In `local`/`development` a dev-only `GET {base}/builder`
  route renders an empty `Builder` page (`tables: []`); it has no backing
  functionality.
- **No shipped UI bundle.** `ui/dist` does not exist in this adapter yet, so
  `vendor:publish --tag=quaestor-assets` has nothing to copy and
  `/_quaestor/assets/...` returns 404. Add a bundle there to serve it.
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

`GET /_quaestor/assets/{path}` serves files from `ui/dist` only: both the
root and the requested path are `realpath`'d and the result must stay inside
the root, so `..` traversal, absolute paths, directories and missing files all
return 404. The assets are public static files (the same bundle
`vendor:publish` would copy to `public/vendor`), so the route deliberately
stays outside the `web` group: it carries no authorization, and sessions,
cookies and CSRF tokens add nothing for a GET-only static file handler.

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
  `canCreate` / `canUpdate` / `canDelete` in the Inertia props only hide UI
  controls; the route is the server-side guard.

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

## Install

```json
{ "require": { "quaestor/laravel-php": "*" } }
```

```bash
composer install
php artisan vendor:publish --tag=quaestor-config   # optional: own the config copy
php artisan vendor:publish --tag=quaestor-assets
php artisan admin:install
```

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
installed.
