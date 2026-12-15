<?php

return [
    'resources_path' => base_path('admin/resources'),
    'base_url' => '/admin',

    // Upload hardening for AdminController::upload - size cap (KB) and an
    // extension allowlist checked by Laravel's `mimes` rule.
    'uploads' => [
        'disk' => 'public',
        'max_kb' => 10240,
        'mimes' => ['jpg', 'jpeg', 'png', 'gif', 'webp', 'pdf', 'txt', 'csv'],
    ],
];
