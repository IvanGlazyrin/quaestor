<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/QuaestorServiceProvider.php';

use Quaestor\LaravelPhp\QuaestorServiceProvider;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

if (! method_exists(QuaestorServiceProvider::class, 'resolveAsset')) {
    fwrite(STDERR, "RED: QuaestorServiceProvider::resolveAsset() is missing - asset path containment is not enforceable\n");
    exit(1);
}

$root = sys_get_temp_dir() . '/quaestor-assets-' . bin2hex(random_bytes(4));
$evil = $root . '-evil';
mkdir($root . '/nested', 0777, true);
mkdir($evil, 0777, true);
file_put_contents($root . '/style.css', 'body{}');
file_put_contents($root . '/nested/app.js', 'console.log(1)');
file_put_contents($evil . '/secret.txt', 'secret');

// Files inside the root resolve to their canonical path.
assert(QuaestorServiceProvider::resolveAsset($root, 'style.css') === realpath($root . '/style.css'));
assert(QuaestorServiceProvider::resolveAsset($root, 'nested/app.js') === realpath($root . '/nested/app.js'));
assert(QuaestorServiceProvider::resolveAsset($root, 'nested\\app.js') === realpath($root . '/nested/app.js'));
// `..` that stays inside the root is still fine.
assert(QuaestorServiceProvider::resolveAsset($root, 'nested/../style.css') === realpath($root . '/style.css'));

// Traversal outside the root - either separator - is refused. The sibling
// directory shares the root's name prefix, so a naive str_starts_with check
// on the unresolved path would let it through.
assert(QuaestorServiceProvider::resolveAsset($root, '../' . basename($evil) . '/secret.txt') === null);
assert(QuaestorServiceProvider::resolveAsset($root, '..\\' . basename($evil) . '\\secret.txt') === null);
assert(QuaestorServiceProvider::resolveAsset($root, 'nested/../../' . basename($evil) . '/secret.txt') === null);

// Absolute paths never resolve inside the root.
assert(QuaestorServiceProvider::resolveAsset($root, '/etc/passwd') === null);
assert(QuaestorServiceProvider::resolveAsset($root, 'C:\\Windows\\win.ini') === null);

// Missing files, directories, empty paths and null bytes are 404s, not errors.
assert(QuaestorServiceProvider::resolveAsset($root, 'missing.css') === null);
assert(QuaestorServiceProvider::resolveAsset($root, 'nested') === null);
assert(QuaestorServiceProvider::resolveAsset($root, '') === null);
assert(QuaestorServiceProvider::resolveAsset($root, "style.css\0.png") === null);

// A missing root (the adapter ships no ui/dist yet) is a 404, not an escape.
assert(QuaestorServiceProvider::resolveAsset($root . '/absent', 'style.css') === null);

array_map('unlink', glob($root . '/nested/*'));
rmdir($root . '/nested');
unlink($root . '/style.css');
unlink($evil . '/secret.txt');
rmdir($evil);
rmdir($root);

echo "OK\n";
