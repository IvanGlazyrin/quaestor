<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/Contract.php';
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

// A missing root is a 404, not an escape.
assert(QuaestorServiceProvider::resolveAsset($root . '/absent', 'style.css') === null);

array_map('unlink', glob($root . '/nested/*'));
rmdir($root . '/nested');
unlink($root . '/style.css');
unlink($evil . '/secret.txt');
rmdir($evil);
rmdir($root);

/*
 * The shipped bundle: ui/dist holds the served subset (app bundle, stylesheet,
 * fonts), and the registered asset route serves those files - and only those.
 */
$dist = __DIR__ . '/../ui/dist';
assert(is_dir($dist), 'the adapter must ship ui/dist (run: node scripts/sync-ui-assets.mjs --target=php)');
foreach (['quaestor-ui.js', 'style.css', 'fonts/geist-latin-wght-normal.woff2'] as $name) {
    assert(is_file($dist . '/' . $name), $name . ' must be part of the served bundle');
    assert(
        QuaestorServiceProvider::resolveAsset($dist, $name) === realpath($dist . '/' . $name),
        $name . ' must resolve inside ui/dist'
    );
}

$GLOBALS['quaestor_test_config'] = [];
\Illuminate\Support\Facades\Route::$registered = [];
$app = new class {
    public function environment($environments)
    {
        return false;
    }

    public function runningInConsole()
    {
        return false;
    }
};
(new QuaestorServiceProvider($app))->boot();

$assetRoute = null;
foreach (\Illuminate\Support\Facades\Route::$registered as $route) {
    if (str_starts_with($route->uri, '/_quaestor/assets/')) {
        $assetRoute = $route;
    }
}
assert($assetRoute !== null, 'the asset route must be registered');
assert(is_callable($assetRoute->handler), 'the asset route must have a handler');

// The handler serves the bundle through the route's own ui/dist root.
$served = ($assetRoute->handler)('quaestor-ui.js');
assert(($served['path'] ?? null) === realpath($dist . '/quaestor-ui.js'), 'the asset route must serve the app bundle');
$served = ($assetRoute->handler)('style.css');
assert(($served['path'] ?? null) === realpath($dist . '/style.css'), 'the asset route must serve the stylesheet');

// Traversal and missing files are 404s through the route as well. The
// traversal target exists (the provider source one level above ui/dist), so
// only the containment check can reject it.
foreach (['../../src/QuaestorServiceProvider.php', 'fonts/missing.woff2'] as $bad) {
    try {
        ($assetRoute->handler)($bad);
        assert(false, $bad . ' must be a 404');
    } catch (\Illuminate\Http\Exceptions\HttpException $e) {
        assert($e->getStatusCode() === 404, $bad . ' must be a 404, got ' . $e->getStatusCode());
    }
}

echo "OK\n";
