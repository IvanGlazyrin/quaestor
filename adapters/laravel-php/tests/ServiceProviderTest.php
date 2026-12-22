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
    \Illuminate\Support\ServiceProvider::$views = [];
    \Inertia\Inertia::$rootView = null;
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
    check(array_key_exists('quaestor-views', $publishables), 'the root view must be publishable as quaestor-views');

    // The package ships the served UI subset, so the assets tag has something
    // to copy and the asset route has something to serve.
    [$assetsFrom] = $publishables['quaestor-assets'];
    check(is_file($assetsFrom . '/quaestor-ui.js'), 'quaestor-assets must ship the app bundle (ui/dist/quaestor-ui.js)');
    check(is_file($assetsFrom . '/style.css'), 'quaestor-assets must ship the stylesheet (ui/dist/style.css)');

    // Views publish into the app's vendor override directory, which Laravel's
    // view finder checks before the package namespace.
    [$viewsFrom, $viewsTo] = $publishables['quaestor-views'];
    check(is_file($viewsFrom . '/app.blade.php'), 'the root view must live in resources/views');
    check(
        str_ends_with(str_replace('\\', '/', $viewsTo), 'views/vendor/quaestor'),
        'views must publish to resources/views/vendor/quaestor'
    );
}

/*
 * The root view: the package registers its view namespace and points Inertia
 * at quaestor::app. An app that wants its own shell (for example the Vite dev
 * setup) overrides config('quaestor.root_view').
 */
$boot([]);
check(\Inertia\Inertia::$rootView === 'quaestor::app', 'boot() must set the package root view');

$namespaces = array_column(\Illuminate\Support\ServiceProvider::$views, 1);
check(in_array('quaestor', $namespaces, true), 'boot() must register the quaestor view namespace');
$expectedViewPath = realpath(__DIR__ . '/../resources/views');
foreach (\Illuminate\Support\ServiceProvider::$views as [$path, $namespace]) {
    if ($namespace === 'quaestor') {
        check(realpath($path) === $expectedViewPath, 'quaestor views must load from resources/views');
    }
}

$boot(['quaestor.root_view' => 'app']);
check(\Inertia\Inertia::$rootView === 'app', 'config root_view must override the package root view');

$rootView = __DIR__ . '/../resources/views/app.blade.php';
check(is_file($rootView), 'the package must ship resources/views/app.blade.php');
if (is_file($rootView)) {
    $blade = file_get_contents($rootView);
    check(str_contains($blade, '@inertiaHead'), 'the root view must render @inertiaHead');
    check(str_contains($blade, '@inertia'), 'the root view must render @inertia');
    check(str_contains($blade, "assetUrl('quaestor-ui.js')"), 'the root view must load the app bundle from the asset route');
    check(str_contains($blade, "assetUrl('style.css')"), 'the root view must load the stylesheet from the asset route');
}

// Asset URLs default to the route the provider registers; a configured base
// moves both the URLs in the root view and the route itself.
if (! method_exists(QuaestorServiceProvider::class, 'assetUrl')) {
    check(false, 'QuaestorServiceProvider::assetUrl() must build URLs for the bundled UI');
} else {
    $GLOBALS['quaestor_test_config'] = [];
    check(QuaestorServiceProvider::assetUrl('quaestor-ui.js') === '/_quaestor/assets/quaestor-ui.js', 'default script URL');
    check(QuaestorServiceProvider::assetUrl('/style.css') === '/_quaestor/assets/style.css', 'default style URL');

    $GLOBALS['quaestor_test_config'] = ['quaestor.assets_url' => '/static/ui/'];
    check(QuaestorServiceProvider::assetUrl('style.css') === '/static/ui/style.css', 'configured asset base');

    $routes = $boot(['quaestor.assets_url' => '/static/ui']);
    check(
        in_array('/static/ui/{path}', array_column($routes, 'uri'), true),
        'the asset route must follow quaestor.assets_url'
    );

    // A root-only asset base must fall back to the default: an empty base
    // registers GET /{path} with `.*` outside every middleware group, which
    // can swallow the app's own routes.
    foreach (['/', '//', '///', '', '   ', null, 42] as $configured) {
        $shown = is_scalar($configured) ? var_export($configured, true) : get_debug_type($configured);
        $GLOBALS['quaestor_test_config'] = ['quaestor.assets_url' => $configured];
        check(
            QuaestorServiceProvider::assetsUrl() === QuaestorServiceProvider::DEFAULT_ASSETS_URL,
            'assetsUrl() must fall back to the default for assets_url ' . $shown
        );
        $uris = array_column($boot(['quaestor.assets_url' => $configured]), 'uri');
        check(
            in_array('/_quaestor/assets/{path}', $uris, true),
            'the asset route must fall back to the default for assets_url ' . $shown
        );
        check(! in_array('/{path}', $uris, true), 'assets_url ' . $shown . ' must not register the catch-all GET /{path}');
        check(! in_array('{path}', $uris, true), 'assets_url ' . $shown . ' must not register the catch-all GET {path}');
    }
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
