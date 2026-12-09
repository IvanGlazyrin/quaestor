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

## Install

```json
{ "require": { "quaestor/laravel-php": "*" } }
```

```bash
composer install
php artisan vendor:publish --tag=quaestor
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
