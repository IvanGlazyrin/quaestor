<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Support\Facades\Route;
use Illuminate\Support\ServiceProvider;

class QuaestorServiceProvider extends ServiceProvider
{
    /** Resource names SchemaLoader accepts (see SchemaLoader::validate). */
    public const RESOURCE_PATTERN = '[A-Za-z_][A-Za-z0-9_]*';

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
        // UI bundle published locally; nothing to a registry.
        $this->publishes([__DIR__ . '/../ui/dist' => public_path('vendor/quaestor')], 'quaestor-assets');

        if ($this->app->runningInConsole()) {
            $this->commands([AdminInstallCommand::class]);
        }

        $this->registerRoutes();
    }

    /**
     * Ordered admin route table. Static URIs MUST come before the {resource}
     * wildcard: Laravel matches routes in registration order, so `POST
     * {resource}` would swallow `POST upload` and `GET {resource}` would
     * swallow `GET builder` if the wildcard were registered first.
     *
     * Every listed permission must pass (they are registered as stacked
     * PermissionMiddleware), mirroring the Go adapter's
     * RequireManage(RequireModel(...)) wrapping of mutation routes.
     *
     * @return list<array{method:string, uri:string, action:string, permissions:list<string>}>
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
            ['method' => 'get', 'uri' => '{resource}', 'action' => 'index', 'permissions' => ['view']],
            ['method' => 'get', 'uri' => '{resource}/create', 'action' => 'create', 'permissions' => ['manage', 'modelCreate']],
            ['method' => 'get', 'uri' => '{resource}/{id}/edit', 'action' => 'edit', 'permissions' => ['manage', 'modelUpdate']],
            ['method' => 'post', 'uri' => '{resource}', 'action' => 'store', 'permissions' => ['manage', 'modelCreate']],
            ['method' => 'put', 'uri' => '{resource}/{id}', 'action' => 'update', 'permissions' => ['manage', 'modelUpdate']],
            ['method' => 'patch', 'uri' => '{resource}/{id}', 'action' => 'update', 'permissions' => ['manage', 'modelUpdate']],
            ['method' => 'delete', 'uri' => '{resource}/{id}', 'action' => 'destroy', 'permissions' => ['manage', 'modelDelete']],
            ['method' => 'post', 'uri' => '{resource}/bulk-delete', 'action' => 'bulkDelete', 'permissions' => ['manage', 'modelDelete']],
        ]);
    }

    private function registerRoutes(): void
    {
        $base = config('quaestor.base_url', '/admin');
        $dev = $this->app->environment(['local', 'development']);

        Route::middleware(['web'])->prefix($base)->group(function () use ($dev) {
            foreach (self::routes($dev) as $r) {
                $route = Route::{$r['method']}($r['uri'], $this->handler($r['action']));
                foreach ($r['permissions'] as $permission) {
                    $route->middleware(PermissionMiddleware::class . ':' . $permission);
                }
                if (str_starts_with($r['uri'], '{resource}')) {
                    // Defense in depth: only schema-valid resource names reach the wildcard.
                    $route->where('resource', self::RESOURCE_PATTERN);
                }
            }
        });

        // Serve embedded UI assets. resolveAsset() only returns files under
        // ui/dist (anything else is a 404). They are public static files (the
        // same bundle `vendor:publish` copies to public/vendor) and need no
        // session, cookies or CSRF token, so the route deliberately stays
        // outside the `web` group; it carries no authorization to weaken.
        Route::get('/_quaestor/assets/{path}', function (string $path) {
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
