<?php

return [
    'resources_path' => base_path('admin/resources'),
    'base_url' => '/admin',

    // Base path serving the bundled UI. The provider registers
    // GET {assets_url}/{path} and the root view loads quaestor-ui.js and
    // style.css from it. Change it only if the default path collides.
    'assets_url' => '/_quaestor/assets',

    // Inertia root view. The package ships `quaestor::app`; point this at
    // your own view (e.g. a Vite-powered `app`) or publish the package views
    // (vendor:publish --tag=quaestor-views) to customize it in place.
    // inertia-laravel's middleware also sets the root view per request from
    // HandleInertiaRequests - set the same value there (see README).
    'root_view' => 'quaestor::app',

    // Route middleware for the admin routes. `web` supplies sessions,
    // cookies and CSRF. Add `auth` (and your permission middleware) for
    // production: the adapter ships no authentication of its own.
    'middleware' => ['web'],

    // Upload hardening for AdminController::upload - size cap (KB) and an
    // extension allowlist checked by Laravel's `mimes` rule.
    'uploads' => [
        'disk' => 'public',
        // Disks POST upload may write to. null = every disk in
        // filesystems.disks (the previous behavior); a list restricts it,
        // and an empty list rejects every upload (422).
        'disks' => null,
        'max_kb' => 10240,
        'mimes' => ['jpg', 'jpeg', 'png', 'gif', 'webp', 'pdf', 'txt', 'csv'],
    ],

    // October-style record actions (`onXxx`), dispatched by
    // POST {base_url}/{resource}/{id}/actions/{handler}. Keys are
    // "{resource}.{handler}" (or "*.{handler}" as a fallback); values are any
    // callable - a [class, method] pair, an invokable class name or a closure.
    // Add `'permission' => 'modelDelete'` (a resource permission slot, a
    // literal Gate ability, or '' for none) next to a `handler` key to
    // override the default modelUpdate check. Example:
    // 'actions' => [
    //     'todos.onSave' => [\App\Quaestor\Actions\SaveTodo::class, 'handle'],
    //     'todos.onDelete' => ['handler' => [\App\Quaestor\Actions\DeleteTodo::class, 'handle'], 'permission' => 'modelDelete'],
    // ],
    'actions' => [],
];
