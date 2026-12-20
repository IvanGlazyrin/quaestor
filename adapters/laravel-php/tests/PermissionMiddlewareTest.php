<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/Contract.php';
require_once __DIR__ . '/../src/PermissionMiddleware.php';

use Quaestor\LaravelPhp\PermissionMiddleware;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

// No declared key: the app has not opted into this action, so it is allowed.
assert(PermissionMiddleware::allows(null) === true);
assert(PermissionMiddleware::allows('') === true);

// A declared key must pass Gate; an unknown ability - or a Gate that cannot
// answer - is denied instead of silently allowed.
assert(PermissionMiddleware::allows('todos.view') === false);

// No Laravel application in this process, so no Gate is configured.
assert(PermissionMiddleware::gateConfigured() === false);

if (! method_exists(PermissionMiddleware::class, 'allowsUnscoped')) {
    fwrite(STDERR, "RED: PermissionMiddleware::allowsUnscoped() is missing - upload fail-open is not preventable\n");
    exit(1);
}

/*
 * Upload-like endpoints have no {resource}: with a configured Gate they must
 * fail closed (mirrors Go authorizeUpload), without a checker the previous
 * open behavior stands.
 */
assert(PermissionMiddleware::allowsUnscoped(null, 'manage', true) === false);
assert(PermissionMiddleware::allowsUnscoped(null, 'manage', false) === true);

// A resolved resource uses its declared key; no declared key means allowed.
assert(PermissionMiddleware::allowsUnscoped(['permissions' => ['manage' => 'todos.manage']], 'manage', true) === false);
assert(PermissionMiddleware::allowsUnscoped(['permissions' => []], 'manage', true) === true);
assert(PermissionMiddleware::allowsUnscoped(['permissions' => ['manage' => '']], 'manage', true) === true);

/*
 * October `requiredPermissions` gate every action of the resource on top of
 * the action key (the Go reference loops them in requirePermission).
 */
if (! method_exists(PermissionMiddleware::class, 'requiredAllows')) {
    fwrite(STDERR, "RED: PermissionMiddleware::requiredAllows() is missing - requiredPermissions is not enforced\n");
    exit(1);
}
assert(PermissionMiddleware::requiredAllows(null) === true);
assert(PermissionMiddleware::requiredAllows(['requiredPermissions' => []]) === true);
assert(PermissionMiddleware::requiredAllows(['requiredPermissions' => ['todos.feature']]) === false);
\Illuminate\Support\Facades\Gate::$abilities = ['todos.feature'];
assert(PermissionMiddleware::requiredAllows(['requiredPermissions' => ['todos.feature']]) === true);
\Illuminate\Support\Facades\Gate::$abilities = [];

// Declared permission keys granted by the Gate are what the UI receives as
// the shared `permissions` prop.
if (! method_exists(PermissionMiddleware::class, 'granted')) {
    fwrite(STDERR, "RED: PermissionMiddleware::granted() is missing - the permissions prop cannot be built\n");
    exit(1);
}
\Illuminate\Support\Facades\Gate::$abilities = ['todos.view'];
assert(PermissionMiddleware::granted(['permissions' => ['view' => 'todos.view', 'manage' => 'todos.manage']]) === ['todos.view']);
\Illuminate\Support\Facades\Gate::$abilities = [];

/*
 * handle() wiring: the middleware must actually consult allowsUnscoped()
 * instead of just returning $next(). A regression that stops calling the
 * helper (or drops the resolved resource from it) fails these assertions.
 */
if (class_exists(\Illuminate\Container\Container::class)) {
    fwrite(STDERR, "note: Laravel vendor installed; skipping handle() wiring test\n");
} else {
    $middleware = new PermissionMiddleware();

    /** @return array{0:mixed,1:bool,2:?int} [result, next called, abort status] */
    $run = function ($request, string $action = 'manage') use ($middleware): array {
        $called = false;
        $next = function ($request) use (&$called) {
            $called = true;
            return 'next';
        };
        try {
            return [$middleware->handle($request, $next, $action), $called, null];
        } catch (\Throwable $e) {
            return [null, $called, method_exists($e, 'getStatusCode') ? $e->getStatusCode() : null];
        }
    };

    // Upload-style request: no {resource} route segment and no ?resource=.
    $upload = new class extends \Illuminate\Http\Request {
        public function route($param = null, $default = null)
        {
            return $default;
        }

        public function query($key = null, $default = null)
        {
            return $default;
        }
    };

    // Without a Gate the upload route keeps its open behavior...
    [$result, $called, $status] = $run($upload);
    assert($result === 'next' && $called === true && $status === null, 'upload without a Gate must pass');

    // ...but with a Gate configured it fails closed. If handle() stopped
    // calling allowsUnscoped(), the request would pass through here.
    \Illuminate\Support\Facades\Facade::$app = new class {
        public function bound($key)
        {
            return $key === 'gate';
        }
    };
    [$result, $called, $status] = $run($upload);
    assert($result === null && $called === false && $status === 403, 'upload with a Gate must abort 403');
    \Illuminate\Support\Facades\Facade::$app = null;

    // A resolved resource with a declared key is denied when the Gate cannot
    // answer it; app(SchemaLoader::class) is served by a tiny loader stub.
    $GLOBALS['quaestor_test_app'] = new class(['todos' => [
        'permissions' => ['view' => 'todos.view'],
        'requiredPermissions' => ['todos.feature'],
    ]]) {
        public function __construct(private array $resources)
        {
        }

        public function make($abstract)
        {
            return new class($this->resources) {
                public function __construct(private array $resources)
                {
                }

                public function get(string $name): ?array
                {
                    return $this->resources[$name] ?? null;
                }
            };
        }
    };
    $resource = new class extends \Illuminate\Http\Request {
        public function route($param = null, $default = null)
        {
            return $param === 'resource' ? 'todos' : $default;
        }

        public function query($key = null, $default = null)
        {
            return $default;
        }
    };
    [$result, $called, $status] = $run($resource, 'view');
    assert($result === null && $called === false && $status === 403, 'declared resource key must be enforced');

    // requiredPermissions is checked before the action key: a view grant alone
    // is not enough while the required permission is missing.
    \Illuminate\Support\Facades\Gate::$abilities = ['todos.view'];
    [$result, $called, $status] = $run($resource, 'view');
    assert($result === null && $called === false && $status === 403, 'requiredPermissions must be enforced');
    \Illuminate\Support\Facades\Gate::$abilities = ['todos.view', 'todos.feature'];
    [$result, $called, $status] = $run($resource, 'view');
    assert($result === 'next' && $called === true && $status === null, 'granted requiredPermissions must pass');
    \Illuminate\Support\Facades\Gate::$abilities = [];
    unset($GLOBALS['quaestor_test_app']);

    /*
     * Route registration wiring: the model* guards must actually be attached
     * to the mutation routes (canCreate/canUpdate/canDelete in the UI are
     * hints, the server route is the guard), and the public asset route must
     * stay out of the `web` group (sessions/cookies/CSRF). Exercised through
     * the recording Route facade from FrameworkShim.
     */
    require_once __DIR__ . '/../src/QuaestorServiceProvider.php';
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
    (new \Quaestor\LaravelPhp\QuaestorServiceProvider($app))->boot();

    $routeFor = function (string $method, string $uri) {
        foreach (\Illuminate\Support\Facades\Route::$registered as $route) {
            if ($route->method === $method && $route->uri === $uri) {
                return $route;
            }
        }
        return null;
    };
    foreach ([
        ['get', '{resource}/create', 'modelCreate'],
        ['get', '{resource}/{id}/edit', 'modelUpdate'],
        ['post', '{resource}', 'modelCreate'],
        ['put', '{resource}/{id}', 'modelUpdate'],
        ['patch', '{resource}/{id}', 'modelUpdate'],
        ['delete', '{resource}/{id}', 'modelDelete'],
        ['post', '{resource}/bulk-delete', 'modelDelete'],
    ] as [$method, $uri, $model]) {
        $route = $routeFor($method, $uri);
        assert($route !== null, "$method $uri must be registered");
        assert(in_array(PermissionMiddleware::class . ':manage', $route->middleware, true), "$method $uri must keep the manage guard");
        assert(in_array(PermissionMiddleware::class . ':' . $model, $route->middleware, true), "$method $uri must enforce $model");
    }

    // index enforces permissions.view AND the October modelView key, like the
    // Go reference (RequireView(RequireModel("view"))).
    $index = $routeFor('get', '{resource}');
    assert($index !== null, 'index route must be registered');
    assert(in_array(PermissionMiddleware::class . ':view', $index->middleware, true), 'index keeps the view guard');
    assert(in_array(PermissionMiddleware::class . ':modelView', $index->middleware, true), 'index must enforce modelView');

    // Asset serving is public static files: no session/cookies/CSRF.
    $asset = $routeFor('get', '/_quaestor/assets/{path}');
    assert($asset !== null, 'asset route must be registered');
    assert(! in_array('web', $asset->middleware, true), 'asset route must not join the web group');
}

echo "OK\n";
