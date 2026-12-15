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

| Component | Responsibility |
| --- | --- |
| `SchemaLoader` | load `admin/resources/*.yaml`, validate + normalize, build navigation |
| `AdminController` | index / create / edit / store / update / destroy / bulk delete / upload |
| `PermissionMiddleware` | string-permission checks per action |
| `QueryBuilder` | whitelisted, parameterized queries |
| `Validation` | Laravel-style rules from YAML |
| `AdminInstallCommand` | scaffold resources / publish UI |
| `QuaestorServiceProvider` | package registration (config + routes + views) |

Configuration lives in `config/quaestor.php`.

## Configuration

The service provider merges the package config, so an app-level copy overrides
it. The whole file today:

```php
<?php

return [
    'resources_path' => base_path('admin/resources'),
    'base_url' => '/admin',
];
```

`resources_path` is the YAML resource directory; `base_url` is the route
prefix. In `local` / `development` the `SchemaLoader` runs in dev mode and the
Builder route is registered.

## Routes and controller

`QuaestorServiceProvider` registers the routes itself - there are no
per-resource controllers:

```php
Route::middleware('web')->prefix(config('quaestor.base_url', '/admin'))->group(function () {
    Route::get('{resource}', [AdminController::class, 'index']);
    Route::get('{resource}/create', [AdminController::class, 'create']);
    Route::get('{resource}/{id}/edit', [AdminController::class, 'edit']);
    Route::post('{resource}', [AdminController::class, 'store'])->middleware(PermissionMiddleware::class . ':manage');
    // PUT/PATCH {resource}/{id}, DELETE {resource}/{id},
    // POST {resource}/bulk-delete, POST upload - same "manage" middleware
});
```

Each action resolves the resource from YAML and renders an Inertia page. The
list action is the whole pipeline in miniature:

```php
$res = $this->loader->get($resource) ?? abort(404);
$built = QueryBuilder::select($res, $q);   // $q = page/perPage/sort/dir/search/filters
$records = DB::select($built['sql'], $built['bindings']);

return Inertia::render('ResourceIndex', [
    'resource' => $res,
    'records' => $records,
    'navigation' => $this->loader->navigation('/admin', fn ($perm) => true),
]);
```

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
- no VitePress-documented widget previews.

The Go adapter remains the reference implementation. Track the shared
contract in the [Quaestor repository](https://github.com/IvanGlazyrin/quaestor)
(`spec/inertia-contract.ts`).
