<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Support\Facades\Route;
use Illuminate\Support\ServiceProvider;

class QuaestorServiceProvider extends ServiceProvider
{
    /** Resource names SchemaLoader accepts (see SchemaLoader::validate). */
    public const RESOURCE_PATTERN = '[A-Za-z_][A-Za-z0-9_]*';

    /** Relation field names: the same identifier grammar as resource names. */
    public const RELATION_PATTERN = '[A-Za-z_][A-Za-z0-9_]*';

    /**
     * Related record ids in the URL: numeric ids, UUIDs and value-field codes.
     * A superset of RESOURCE_PATTERN, which rejects a leading digit - the
     * common case is a numeric primary key.
     */
    public const RELATED_ID_PATTERN = '[A-Za-z0-9_.\-]+';

    /** Default admin route prefix when the config is missing or invalid. */
    public const DEFAULT_BASE_URL = '/admin';

    /** October `onXxx` handler names in `{id}/actions/{handler}` URLs. */
    public const HANDLER_PATTERN = '[A-Za-z_][A-Za-z0-9_]*';

    /** Default base path serving the bundled UI (mirrors the Go adapter). */
    public const DEFAULT_ASSETS_URL = '/_quaestor/assets';

    public function register(): void
    {
        $this->mergeConfigFrom(__DIR__ . '/../config/quaestor.php', 'quaestor');
        $this->app->singleton(SchemaLoader::class, fn () => new SchemaLoader(
            config('quaestor.resources_path', base_path('admin/resources')),
            $this->app->environment(['local', 'development']),
        ));
    }

    public function boot(): void
    {
        // The package root view (quaestor::app) renders the Inertia page and
        // the UI script/style from the asset route. Apps can override the
        // namespace view by publishing it into resources/views/vendor.
        $this->loadViewsFrom(__DIR__ . '/../resources/views', 'quaestor');

        // Package config, root view and UI bundle are publishable so an app
        // can own them.
        foreach (self::publishables() as $tag => [$from, $to]) {
            $this->publishes([$from => $to], $tag);
        }

        if ($this->app->runningInConsole()) {
            $this->commands([AdminInstallCommand::class]);
        }

        // Same version as the per-page props, shared globally so every Inertia
        // response (including the app's own pages) carries it.
        if (class_exists(\Inertia\Inertia::class)) {
            \Inertia\Inertia::share(self::inertiaShared());

            // The default root view; config('quaestor.root_view') lets an app
            // point Inertia at its own shell (e.g. a Vite-powered view). Note
            // that inertia-laravel's middleware calls setRootView() per
            // request with its own $rootView - an app that wants this shell
            // must set the same value on HandleInertiaRequests.
            $rootView = config('quaestor.root_view', 'quaestor::app');
            if (is_string($rootView) && $rootView !== '') {
                \Inertia\Inertia::setRootView($rootView);
            }
        }

        $this->registerRoutes();
    }

    /**
     * Publishable paths by tag: the package config, the UI bundle and the
     * root view. Exposed so the test asserts it without a booted framework.
     *
     * @return array<string,array{0:string,1:string}> tag => [source, destination]
     */
    public static function publishables(): array
    {
        return [
            'quaestor-config' => [__DIR__ . '/../config/quaestor.php', config_path('quaestor.php')],
            // UI bundle published locally; nothing to a registry.
            'quaestor-assets' => [__DIR__ . '/../ui/dist', public_path('vendor/quaestor')],
            // Published views let an app customize the root view in place.
            'quaestor-views' => [__DIR__ . '/../resources/views', resource_path('views/vendor/quaestor')],
        ];
    }

    /**
     * Props shared with every Inertia response through Inertia::share().
     * Exposed so the test asserts it without a booted framework.
     *
     * @return array<string,int>
     */
    public static function inertiaShared(): array
    {
        return ['contractVersion' => Contract::VERSION];
    }

    /**
     * Normalize a configured admin base URL into a route prefix: exactly one
     * leading slash, no trailing slash, '' when mounted at the root. An empty
     * or non-string value falls back to '/admin', mirroring the Go adapter's
     * baseURL(). Both the route table and the controller props use this.
     */
    public static function normalizeBaseUrl(mixed $value): string
    {
        if (! is_string($value) || trim($value) === '') {
            return self::DEFAULT_BASE_URL;
        }
        return rtrim('/' . trim(trim($value), '/'), '/');
    }

    /** Admin route prefix from config - the single source for routes and props. */
    public static function baseUrl(): string
    {
        return self::normalizeBaseUrl(config('quaestor.base_url', self::DEFAULT_BASE_URL));
    }

    /**
     * Normalize the configured asset base: exactly one leading slash, no
     * trailing slash. An empty or non-string value falls back to the default,
     * and so does a value that normalizes to the root ('/', '//'): an empty
     * base would register `GET /{path}` with `.*` outside every middleware
     * group and could swallow the application's own routes.
     */
    public static function normalizeAssetsUrl(mixed $value): string
    {
        if (! is_string($value) || trim($value) === '') {
            return self::DEFAULT_ASSETS_URL;
        }
        $path = trim(trim($value), '/');

        return $path === '' ? self::DEFAULT_ASSETS_URL : '/' . $path;
    }

    /** Base path serving the bundled UI - used by the route and the root view. */
    public static function assetsUrl(): string
    {
        return self::normalizeAssetsUrl(config('quaestor.assets_url', self::DEFAULT_ASSETS_URL));
    }

    /** URL of one file in the bundled UI, e.g. quaestor-ui.js or style.css. */
    public static function assetUrl(string $file): string
    {
        return rtrim(self::assetsUrl(), '/') . '/' . ltrim($file, '/');
    }

    /**
     * Ordered admin route table. Static URIs MUST come before the {resource}
     * wildcard: Laravel matches routes in registration order, so `POST
     * {resource}` would swallow `POST upload` and `GET {resource}` would
     * swallow `GET builder` if the wildcard were registered first. The same
     * rule puts `GET {resource}/{id}/edit` before the `{id}/{relation}`
     * wildcard.
     *
     * Every listed permission must pass (they are registered as stacked
     * PermissionMiddleware), mirroring the Go adapter's
     * RequireManage(RequireModel(...)) wrapping of mutation routes.
     *
     * @return list<array{method:string, uri:string, action:string, permissions:list<string>, wheres?:array<string,string>}>
     */
    public static function routes(bool $dev): array
    {
        $routes = [
            ['method' => 'post', 'uri' => 'upload', 'action' => 'upload', 'permissions' => ['manage']],
        ];
        if ($dev) {
            $routes[] = ['method' => 'get', 'uri' => 'builder', 'action' => 'builder', 'permissions' => []];
        }

        return array_merge($routes, [
            ['method' => 'get', 'uri' => '{resource}', 'action' => 'index', 'permissions' => ['view', 'modelView']],
            ['method' => 'get', 'uri' => '{resource}/create', 'action' => 'create', 'permissions' => ['manage', 'modelCreate']],
            ['method' => 'get', 'uri' => '{resource}/{id}/edit', 'action' => 'edit', 'permissions' => ['manage', 'modelUpdate']],
            ['method' => 'post', 'uri' => '{resource}', 'action' => 'store', 'permissions' => ['manage', 'modelCreate']],
            ['method' => 'put', 'uri' => '{resource}/{id}', 'action' => 'update', 'permissions' => ['manage', 'modelUpdate']],
            ['method' => 'patch', 'uri' => '{resource}/{id}', 'action' => 'update', 'permissions' => ['manage', 'modelUpdate']],
            ['method' => 'delete', 'uri' => '{resource}/{id}', 'action' => 'destroy', 'permissions' => ['manage', 'modelDelete']],
            ['method' => 'post', 'uri' => '{resource}/bulk-delete', 'action' => 'bulkDelete', 'permissions' => ['manage', 'modelDelete']],
            // Go-parity endpoints: reorder (list.reorder), CSV import/export
            // (list.importable / list.exportable). They are 2-segment routes,
            // so they cannot shadow the relation wildcards below.
            ['method' => 'post', 'uri' => '{resource}/reorder', 'action' => 'reorder', 'permissions' => ['manage', 'modelUpdate']],
            ['method' => 'get', 'uri' => '{resource}/export', 'action' => 'export', 'permissions' => ['view', 'modelView']],
            ['method' => 'post', 'uri' => '{resource}/import', 'action' => 'import', 'permissions' => ['manage', 'modelCreate']],
            // RelationManager endpoints (the Go adapter's relation routes).
            // GET {id}/edit is registered above, so it wins over the
            // GET {id}/{relation} wildcard; {relation} and {relatedId} are
            // constrained by registerRoutes().
            ['method' => 'get', 'uri' => '{resource}/{id}/{relation}', 'action' => 'relationIndex', 'permissions' => ['manage'], 'wheres' => ['relation' => self::RELATION_PATTERN]],
            ['method' => 'post', 'uri' => '{resource}/{id}/{relation}', 'action' => 'relationStore', 'permissions' => ['manage', 'modelCreate'], 'wheres' => ['relation' => self::RELATION_PATTERN]],
            ['method' => 'put', 'uri' => '{resource}/{id}/{relation}/{relatedId}', 'action' => 'relationUpdate', 'permissions' => ['manage', 'modelUpdate'], 'wheres' => ['relation' => self::RELATION_PATTERN, 'relatedId' => self::RELATED_ID_PATTERN]],
            ['method' => 'delete', 'uri' => '{resource}/{id}/{relation}/{relatedId}', 'action' => 'relationDestroy', 'permissions' => ['manage', 'modelDelete'], 'wheres' => ['relation' => self::RELATION_PATTERN, 'relatedId' => self::RELATED_ID_PATTERN]],
            // October-style record actions (`onXxx`): {id}/actions/{handler}
            // is 4 segments, so it cannot shadow the relation routes (3
            // segments, or 4 for other verbs). The model permission is
            // per-action and checked in the controller, so the route only
            // stacks `manage` - like the Go reference.
            ['method' => 'post', 'uri' => '{resource}/{id}/actions/{handler}', 'action' => 'action', 'permissions' => ['manage'], 'wheres' => ['handler' => self::HANDLER_PATTERN]],
        ]);
    }

    private function registerRoutes(): void
    {
        $base = self::baseUrl();
        $dev = $this->app->environment(['local', 'development']);

        // Middleware group from config so apps can add `auth`/permission
        // middleware; `web` stays the default.
        $middleware = config('quaestor.middleware', ['web']);
        $middleware = is_array($middleware) ? array_values(array_filter($middleware, 'is_string')) : [];
        if ($middleware === []) {
            $middleware = ['web'];
        }

        Route::middleware($middleware)->prefix($base)->group(function () use ($dev) {
            foreach (self::routes($dev) as $r) {
                $route = Route::{$r['method']}($r['uri'], $this->handler($r['action']));
                foreach ($r['wheres'] ?? [] as $name => $pattern) {
                    $route->where($name, $pattern);
                }
                foreach ($r['permissions'] as $permission) {
                    $route->middleware(PermissionMiddleware::class . ':' . $permission);
                }
                if (str_starts_with($r['uri'], '{resource}')) {
                    // Defense in depth: only schema-valid resource names reach the wildcard.
                    $route->where('resource', self::RESOURCE_PATTERN);
                }
            }
        });

        // Serve bundled UI assets. resolveAsset() only returns files under
        // ui/dist (anything else is a 404). They are public static files (the
        // same bundle `vendor:publish` copies to public/vendor) and need no
        // session, cookies or CSRF token, so the route deliberately stays
        // outside the `web` group; it carries no authorization to weaken.
        Route::get(self::assetsUrl() . '/{path}', function (string $path) {
            $file = self::resolveAsset(__DIR__ . '/../ui/dist', $path);
            if ($file === null) {
                abort(404);
            }
            return response()->file($file);
        })->where('path', '.*');
    }

    /** Route handler for a route-table action. */
    private function handler(string $action)
    {
        if ($action === 'builder') {
            return fn () => inertia('Builder', Contract::props([
                'environment' => $this->app->environment(),
                'tables' => [],
            ]));
        }

        if (str_starts_with($action, 'relation')) {
            return [RelationController::class, $action];
        }

        if ($action === 'reorder') {
            return [ReorderController::class, 'reorder'];
        }

        if ($action === 'export' || $action === 'import') {
            return [ImportExportController::class, $action];
        }

        if ($action === 'action') {
            return [ActionController::class, 'run'];
        }

        return [AdminController::class, $action];
    }

    /**
     * Resolve a requested UI asset to a real file inside $root, or null.
     * Both sides are realpath'd, so `..` segments (with either separator)
     * cannot escape the UI directory; directories, missing files, absolute
     * paths and null bytes are rejected.
     */
    public static function resolveAsset(string $root, string $path): ?string
    {
        if ($path === '' || str_contains($path, "\0")) {
            return null;
        }

        $base = realpath($root);
        if ($base === false) {
            return null;
        }

        $relative = str_replace(['/', '\\'], DIRECTORY_SEPARATOR, $path);
        if (str_starts_with($relative, DIRECTORY_SEPARATOR) || preg_match('#^[A-Za-z]:[/\\\\]#', $relative)) {
            return null;
        }

        $target = realpath($base . DIRECTORY_SEPARATOR . $relative);
        if ($target === false || ! is_file($target)) {
            return null;
        }

        $prefix = rtrim($base, DIRECTORY_SEPARATOR) . DIRECTORY_SEPARATOR;
        if (! str_starts_with($target, $prefix)) {
            return null;
        }

        return $target;
    }
}
