<?php

return [
    'resources_path' => base_path('admin/resources'),
    'base_url' => '/admin',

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
];
