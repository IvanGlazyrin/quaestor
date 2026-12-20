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

if (! method_exists(QuaestorServiceProvider::class, 'routes')) {
    fwrite(STDERR, "RED: QuaestorServiceProvider::routes() is missing - route order is not inspectable\n");
    exit(1);
}

$routes = QuaestorServiceProvider::routes(true);

$position = function (string $method, string $uri) use ($routes): int {
    foreach ($routes as $i => $r) {
        if ($r['method'] === $method && $r['uri'] === $uri) {
            return $i;
        }
    }
    return -1;
};

/*
 * Laravel matches routes in registration order. A {resource} wildcard
 * registered before a static URI swallows it: POST /admin/upload would hit
 * store(), GET /admin/builder would hit index().
 */
assert($position('post', 'upload') !== -1, 'upload route must exist');
assert($position('post', 'upload') < $position('post', '{resource}'), 'POST upload must precede POST {resource}');
assert($position('get', 'builder') !== -1, 'builder route must exist in dev mode');
assert($position('get', 'builder') < $position('get', '{resource}'), 'GET builder must precede GET {resource}');

// Builder is a dev-only route.
$prod = QuaestorServiceProvider::routes(false);
assert(! in_array('builder', array_column($prod, 'uri'), true), 'builder must not be registered outside local/development');

// index enforces permissions.view AND the October modelView key, like the Go
// reference (RequireView(RequireModel("view"))).
$index = null;
foreach ($routes as $r) {
    if ($r['method'] === 'get' && $r['uri'] === '{resource}') {
        $index = $r;
    }
}
assert($index !== null, 'index route must exist');
assert(in_array('view', $index['permissions'], true), 'index keeps the view guard');
assert(in_array('modelView', $index['permissions'], true), 'index must enforce modelView');

// Every route is a real verb + action; the wildcard routes are CRUD routes.
$verbs = ['get', 'post', 'put', 'patch', 'delete'];
foreach ($routes as $r) {
    assert(in_array($r['method'], $verbs, true), 'unknown verb ' . $r['method']);
    assert(is_string($r['uri']) && $r['uri'] !== '', 'uri required');
    assert(is_string($r['action']) && $r['action'] !== '', 'action required');
}

// The {resource} wildcard is constrained to names SchemaLoader accepts.
$pattern = '/^' . QuaestorServiceProvider::RESOURCE_PATTERN . '$/';
assert(preg_match($pattern, 'todos') === 1);
assert(preg_match($pattern, '_archive2') === 1);
assert(preg_match($pattern, '..') === 0);
assert(preg_match($pattern, '../config') === 0);
assert(preg_match($pattern, 'foo/bar') === 0);
assert(preg_match($pattern, 'foo.bar') === 0);
assert(preg_match($pattern, '') === 0);

echo "OK\n";
