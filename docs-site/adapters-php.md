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

| Component                 | Responsibility                                                          |
| ------------------------- | ----------------------------------------------------------------------- |
| `SchemaLoader`            | load `admin/resources/*.yaml`, validate + normalize, build navigation   |
| `AdminController`         | index / create / edit / store / update / destroy / bulk delete / upload |
| `PermissionMiddleware`    | string-permission checks per action                                     |
| `QueryBuilder`            | whitelisted, parameterized queries                                      |
| `Validation`              | Laravel-style rules from YAML                                           |
| `AdminInstallCommand`     | scaffold resources / publish UI                                         |
| `QuaestorServiceProvider` | package registration (config + routes + views)                          |

Configuration lives in `config/quaestor.php`.

## Configuration

The service provider merges the package config, so an app-level copy overrides
it. The whole file today:

```php
<?php

return [
    'resources_path' => base_path('admin/resources'),
    'base_url' => '/admin',
    'uploads' => [
        'disk' => 'public',
        'max_kb' => 10240,
        'mimes' => ['jpg', 'jpeg', 'png', 'gif', 'webp', 'pdf', 'txt', 'csv'],
    ],
];
```

`resources_path` is the YAML resource directory; `base_url` is the route
prefix; `uploads` caps upload size and extensions (see below). In `local` /
`development` the `SchemaLoader` runs in dev mode and the Builder route is
registered.

## Routes and controller

`QuaestorServiceProvider` registers the routes itself - there are no
per-resource controllers:

```php
Route::middleware('web')->prefix(config('quaestor.base_url', '/admin'))->group(function () {
    Route::get('{resource}', [AdminController::class, 'index'])->middleware(PermissionMiddleware::class . ':view');
    Route::get('{resource}/create', [AdminController::class, 'create'])->middleware(PermissionMiddleware::class . ':view');
    Route::get('{resource}/{id}/edit', [AdminController::class, 'edit'])->middleware(PermissionMiddleware::class . ':view');
    Route::post('{resource}', [AdminController::class, 'store'])->middleware(PermissionMiddleware::class . ':manage');
    // PUT/PATCH {resource}/{id}, DELETE {resource}/{id},
    // POST {resource}/bulk-delete, POST upload - same "manage" middleware
});
```

`PermissionMiddleware` allows an action whose resource declares no permission
key, and checks a declared key through Laravel's `Gate`. A Gate error denies
the request (it never fails open). Upload routes have no `{resource}` segment,
so the UI scopes them with `?resource=` and the middleware resolves that query
parameter instead.

Each action resolves the resource from YAML and renders an Inertia page. The
list action is the whole pipeline in miniature:

```php
// AdminController::index - the list pipeline in miniature
$res = $this->resource($resource);
$list = $res['list'] ?? [];
$q = [
    'page' => max(1, (int) $r->query('page', 1)),
    'perPage' => max(1, (int) $r->query('perPage', $list['perPage'] ?? 15)),
    'sort' => $r->query('sort', $list['defaultSort']['field'] ?? null),
    'dir' => in_array($r->query('dir'), ['asc', 'desc'], true) ? $r->query('dir') : ($list['defaultSort']['dir'] ?? 'asc'),
    'search' => $r->query('search', ''),
    'filters' => $this->safeFilters($r, $list['filters'] ?? []),
];

$built = QueryBuilder::select($res, $q);
$records = DB::select($built['sql'], $built['bindings']);
$total = (int) (DB::selectOne($built['countSql'], $built['countBindings'])->{'count'} ?? 0);

return Inertia::render('ResourceIndex', [
    'resource' => $res,
    'records' => [                       // paginator envelope
        'data' => array_map(fn ($x) => (array) $x, $records),
        'total' => $total,
        'perPage' => $q['perPage'],
        'currentPage' => $q['page'],
        'lastPage' => max(1, (int) ceil($total / max(1, $q['perPage']))),
        'from' => $total ? (($q['page'] - 1) * $q['perPage'] + 1) : 0,
        'to' => min($total, $q['page'] * $q['perPage']),
    ],
    'query' => $q,
    'baseUrl' => '/admin/' . $res['resource'],
    'navigation' => $this->navigation($r),
    'canManage' => $this->canManage($res),
]);
```

## Uploads

`POST /admin/upload` accepts a multipart `file` (plus an optional `disk`) and
validates it against the `uploads` config: `max_kb` size cap and the `mimes`
extension allowlist. The file is stored under `admin/` on the requested disk
(default `uploads.disk`). When the request carries `?resource=<name>` (the UI
does), the route middleware enforces that resource's `manage` permission.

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
php artisan vendor:publish --tag=quaestor-assets
php artisan admin:install
```

## Status

Partial. It does not yet reach Go-adapter parity:

- no RelationController / RelationManager endpoints;
- no relation synchronization in form saving;
- no Builder;
- no VitePress-documented widget previews;
- uploads are size/extension limited, but private-disk files have no
  authorized download route yet (public disks are served directly).

The Go adapter remains the reference implementation. Track the shared
contract in the [Quaestor repository](https://github.com/IvanGlazyrin/quaestor)
(`spec/inertia-contract.ts`).
