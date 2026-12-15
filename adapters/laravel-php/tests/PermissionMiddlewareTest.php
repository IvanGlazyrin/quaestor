<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/../src/PermissionMiddleware.php';

use Quaestor\LaravelPhp\PermissionMiddleware;

// No declared key: the app has not opted into this action, so it is allowed.
assert(PermissionMiddleware::allows(null) === true);
assert(PermissionMiddleware::allows('') === true);

// A declared key must pass Gate; an unknown ability - or a Gate that cannot
// answer - is denied instead of silently allowed.
assert(PermissionMiddleware::allows('todos.view') === false);

echo "OK\n";
