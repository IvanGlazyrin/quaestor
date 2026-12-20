<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/Contract.php';
require_once __DIR__ . '/../src/QuaestorServiceProvider.php';

use Quaestor\LaravelPhp\Contract;
use Quaestor\LaravelPhp\QuaestorServiceProvider;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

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

/** Boot the provider with a config and return the recorded routes. */
$boot = function (array $config) use ($app): array {
    \Illuminate\Support\Facades\Route::$registered = [];
    $GLOBALS['quaestor_test_config'] = $config;
    (new QuaestorServiceProvider($app))->boot();
    return \Illuminate\Support\Facades\Route::$registered;
};

$isAsset = fn ($route): bool => $route->uri === '/_quaestor/assets/{path}';

// The admin route group comes from config, so an app can add auth there.
foreach ($boot(['quaestor.middleware' => ['web', 'auth']]) as $route) {
    if ($isAsset($route)) {
        continue;
    }
    check(in_array('web', $route->middleware, true), $route->uri . ' must keep the web group');
    check(in_array('auth', $route->middleware, true), $route->uri . ' must use the configured auth middleware');
}

// Default stays ['web'] when the app does not configure a group.
foreach ($boot([]) as $route) {
    if ($isAsset($route)) {
        continue;
    }
    check(! in_array('auth', $route->middleware, true), 'web is the default middleware group');
    check(in_array('web', $route->middleware, true), 'web is the default middleware group');
}

/*
 * One normalized prefix for every admin route: the controller props and the
 * registered routes read the same value, so '' / '/' / non-strings cannot
 * diverge (a '/' prefix used to yield '//todos' props).
 */
foreach ([
    ['/panel', '/panel'],
    ['panel/', '/panel'],
    ['/panel//', '/panel'],
    ['/', ''],
    ['', '/admin'],
    [null, '/admin'],
    [['panel'], '/admin'],
    [42, '/admin'],
] as [$configured, $expected]) {
    $shown = is_scalar($configured) ? var_export($configured, true) : get_debug_type($configured);
    $routes = $boot(['quaestor.base_url' => $configured]);
    $admin = array_values(array_filter($routes, fn ($route) => ! $isAsset($route)));
    check($admin !== [], 'routes must be registered for base_url ' . $shown);
    foreach ($admin as $route) {
        check($route->prefix === $expected, $route->uri . " prefix must be '$expected' for base_url $shown, got " . var_export($route->prefix, true));
    }

    // {resource} wildcard constraints are attached to every wildcard route.
    foreach ($routes as $route) {
        if (str_starts_with($route->uri, '{resource}')) {
            check(
                ($route->wheres['resource'] ?? null) === QuaestorServiceProvider::RESOURCE_PATTERN,
                $route->uri . ' must constrain {resource} to RESOURCE_PATTERN'
            );
        }
    }

    // The asset route is a public static file outside the admin prefix.
    $asset = null;
    foreach ($routes as $route) {
        if ($isAsset($route)) {
            $asset = $route;
        }
    }
    check($asset !== null, 'asset route must be registered');
    check($asset->prefix === null, 'asset route must stay outside the admin prefix');
    check(($asset->wheres['path'] ?? null) === '.*', 'asset path must be constrained to .*');
}

/*
 * Publishable tags and the shared contract version are declared by the
 * provider itself, so these checks are framework-independent and run with or
 * without vendor/ installed.
 */
if (! method_exists(QuaestorServiceProvider::class, 'publishables')) {
    check(false, 'QuaestorServiceProvider::publishables() must expose the publish tags');
} else {
    $publishables = QuaestorServiceProvider::publishables();
    check(array_key_exists('quaestor-config', $publishables), 'config must be publishable as quaestor-config');
    check(array_key_exists('quaestor-assets', $publishables), 'UI assets must be publishable as quaestor-assets');
}

if (! method_exists(QuaestorServiceProvider::class, 'inertiaShared')) {
    check(false, 'QuaestorServiceProvider::inertiaShared() must expose the globally shared props');
} else {
    check(
        QuaestorServiceProvider::inertiaShared()['contractVersion'] === Contract::VERSION,
        'contractVersion must be shared with Inertia'
    );
}

// Wiring through the facades is observable with the shim only; with the real
// framework it needs a booted Laravel app. Integration note: in an app with
// vendor/ installed, verify that `php artisan vendor:publish --tag=
// quaestor-config` and `--tag=quaestor-assets` list files, and that every
// Inertia response carries contractVersion (the provider's share call).
if (property_exists(\Illuminate\Support\ServiceProvider::class, 'published')) {
    $tags = array_map(fn ($p) => $p[1], \Illuminate\Support\ServiceProvider::$published);
    check(in_array('quaestor-config', $tags, true), 'boot() must publish quaestor-config');
    check(in_array('quaestor-assets', $tags, true), 'boot() must publish quaestor-assets');
} else {
    fwrite(STDERR, "note: real Laravel installed; publish wiring needs a Laravel app (integration note above)\n");
}

if (property_exists(\Inertia\Inertia::class, 'shared')) {
    check(\Inertia\Inertia::$shared['contractVersion'] === Contract::VERSION, 'boot() must share contractVersion with Inertia');
} else {
    fwrite(STDERR, "note: real Inertia installed; global share needs a Laravel app (integration note above)\n");
}

checkSummary();

echo "OK\n";
