<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Support\Facades\Route;
use Illuminate\Support\ServiceProvider;

class QuaestorServiceProvider extends ServiceProvider
{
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

    private function registerRoutes(): void
    {
        $base = config('quaestor.base_url', '/admin');
        $mw = ['web'];

        Route::middleware($mw)->prefix($base)->group(function () use ($base) {
            Route::get('{resource}', [AdminController::class, 'index'])->middleware(PermissionMiddleware::class . ':view');
            Route::get('{resource}/create', [AdminController::class, 'create'])->middleware(PermissionMiddleware::class . ':view');
            Route::get('{resource}/{id}/edit', [AdminController::class, 'edit'])->middleware(PermissionMiddleware::class . ':view');
            Route::post('{resource}', [AdminController::class, 'store'])->middleware(PermissionMiddleware::class . ':manage');
            Route::put('{resource}/{id}', [AdminController::class, 'update'])->middleware(PermissionMiddleware::class . ':manage');
            Route::patch('{resource}/{id}', [AdminController::class, 'update'])->middleware(PermissionMiddleware::class . ':manage');
            Route::delete('{resource}/{id}', [AdminController::class, 'destroy'])->middleware(PermissionMiddleware::class . ':manage');
            Route::post('{resource}/bulk-delete', [AdminController::class, 'bulkDelete'])->middleware(PermissionMiddleware::class . ':manage');
            Route::post('upload', [AdminController::class, 'upload'])->middleware(PermissionMiddleware::class . ':manage');
        });

        // serve embedded UI assets
        Route::get('/_quaestor/assets/{path}', fn ($path) => response()->file(__DIR__ . '/../ui/dist/' . $path))->where('path', '.*');

        // Builder: dev only
        if ($this->app->environment(['local', 'development'])) {
            Route::middleware($mw)->get($base . '/builder', fn () => inertia('Builder', [
                'environment' => $this->app->environment(),
                'tables' => [],
            ]));
        }
    }
}
