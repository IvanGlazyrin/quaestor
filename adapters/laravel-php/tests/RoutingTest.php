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

/*
 * Relation endpoints. GET {id}/edit is a static 3-segment URI registered
 * before GET {id}/{relation}: Laravel matches in order, so edit must keep
 * winning over the relation wildcard. Writes stack manage + the October
 * model* key, exactly like the Go reference's route table.
 */
assert($position('get', '{resource}/{id}/edit') < $position('get', '{resource}/{id}/{relation}'), 'GET edit must precede GET relation');
$relationRoutes = [
    ['get', '{resource}/{id}/{relation}', ['manage']],
    ['post', '{resource}/{id}/{relation}', ['manage', 'modelCreate']],
    ['put', '{resource}/{id}/{relation}/{relatedId}', ['manage', 'modelUpdate']],
    ['delete', '{resource}/{id}/{relation}/{relatedId}', ['manage', 'modelDelete']],
];
foreach ($relationRoutes as [$method, $uri, $permissions]) {
    $i = $position($method, $uri);
    assert($i !== -1, "relation route $method $uri must exist");
    assert($routes[$i]['permissions'] === $permissions, "relation route $method $uri permissions");
}

/*
 * Remaining Go-parity endpoints: reorder, CSV import/export and October
 * record actions. Reorder/import/export are 2-segment POST/GET routes;
 * actions live on {resource}/{id}/actions/{handler} (4 segments), so they
 * cannot shadow the relation routes (3 segments, or 4 for other verbs).
 */
$parityRoutes = [
    ['post', '{resource}/reorder', ['manage', 'modelUpdate']],
    ['get', '{resource}/export', ['view', 'modelView']],
    ['post', '{resource}/import', ['manage', 'modelCreate']],
    ['post', '{resource}/{id}/actions/{handler}', ['manage']],
];
foreach ($parityRoutes as [$method, $uri, $permissions]) {
    $i = $position($method, $uri);
    assert($i !== -1, "route $method $uri must exist");
    assert($routes[$i]['permissions'] === $permissions, "route $method $uri permissions");
}

// The action handler segment is an identifier, like resource and relation
// names - the route must constrain it.
$actionRoute = $routes[$position('post', '{resource}/{id}/actions/{handler}')];
assert(isset($actionRoute['wheres']['handler']), 'action handler segment must be constrained');
$handlerPattern = '/^' . QuaestorServiceProvider::HANDLER_PATTERN . '$/';
assert(preg_match($handlerPattern, 'onSave') === 1);
assert(preg_match($handlerPattern, '2') === 0);
assert(preg_match($handlerPattern, 'on-save') === 0);
assert(preg_match($handlerPattern, '..') === 0);

// URL segments are constrained: relation names are identifiers, related ids
// also accept numeric primary keys.
$relationPattern = '/^' . QuaestorServiceProvider::RELATION_PATTERN . '$/';
assert(preg_match($relationPattern, 'tags') === 1);
assert(preg_match($relationPattern, '2') === 0);
assert(preg_match($relationPattern, '..') === 0);
$relatedIdPattern = '/^' . QuaestorServiceProvider::RELATED_ID_PATTERN . '$/';
assert(preg_match($relatedIdPattern, '15') === 1, 'numeric ids are the common case');
assert(preg_match($relatedIdPattern, 'P1') === 1);
assert(preg_match($relatedIdPattern, 'a/b') === 0);
assert(preg_match($relatedIdPattern, '..%2Fconfig') === 0);

echo "OK\n";
