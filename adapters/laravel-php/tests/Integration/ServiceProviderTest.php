<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Illuminate\Routing\Route as LaravelRoute;
use Illuminate\Routing\RouteCollection;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\Facades\View;
use Illuminate\Support\ServiceProvider;
use Inertia\Inertia;
use Quaestor\LaravelPhp\Contract;
use Quaestor\LaravelPhp\PermissionMiddleware;
use Quaestor\LaravelPhp\QuaestorServiceProvider;

/**
 * The package boots in a real Laravel application: config is merged, routes,
 * views and publish tags are registered, and Inertia receives the shared
 * contract version.
 */
class ServiceProviderTest extends TestCase
{
    public function test_config_is_merged(): void
    {
        $this->assertSame('/admin', config('quaestor.base_url'));
        $this->assertSame('/_quaestor/assets', config('quaestor.assets_url'));
        $this->assertSame(['web'], config('quaestor.middleware'));
        $this->assertSame('quaestor::app', config('quaestor.root_view'));
        // The test app overrides the package default (base_path/admin/resources).
        $this->assertSame(__DIR__ . '/../fixtures/resources', config('quaestor.resources_path'));
    }

    public function test_admin_routes_are_registered(): void
    {
        $uris = $this->routeUris();

        foreach ([
            'admin/{resource}',
            'admin/{resource}/create',
            'admin/{resource}/{id}/edit',
            'admin/{resource}/bulk-delete',
            'admin/{resource}/reorder',
            'admin/{resource}/export',
            'admin/{resource}/import',
            'admin/{resource}/{id}/actions/{handler}',
            'admin/upload',
            '_quaestor/assets/{path}',
        ] as $uri) {
            $this->assertContains($uri, $uris, "route $uri must be registered");
        }

        // Builder is dev-only: the test environment is "testing".
        $this->assertNotContains('admin/builder', $uris);

        $index = $this->route('GET', 'admin/{resource}');
        $this->assertNotNull($index);
        $this->assertSame(
            [PermissionMiddleware::class . ':view', PermissionMiddleware::class . ':modelView'],
            array_values(array_filter(
                $index->gatherMiddleware(),
                fn ($m) => is_string($m) && str_starts_with($m, PermissionMiddleware::class)
            ))
        );
        $this->assertContains('web', $index->gatherMiddleware());
    }

    public function test_builder_route_exists_only_in_dev(): void
    {
        // The route table is built at boot; rebuild it with a dev environment.
        $this->app['env'] = 'local';
        Route::setRoutes(new RouteCollection());
        (new QuaestorServiceProvider($this->app))->boot();

        $uris = $this->routeUris();
        $this->assertContains('admin/builder', $uris);
        $this->assertContains('admin/upload', $uris);
        $this->assertContains('admin/{resource}', $uris);

        // Registration order: static URIs before the {resource} wildcard, or
        // GET builder would be swallowed by GET {resource}.
        $this->assertLessThan(
            array_search('admin/{resource}', $uris, true),
            array_search('admin/builder', $uris, true)
        );

        // The dev page is a real Inertia response carrying the shared version.
        $page = $this->inertiaGet('/admin/builder')->assertOk();
        $this->assertSame('Builder', $page->json('component'));
        $this->assertSame(Contract::VERSION, $page->json('props.contractVersion'));
        $this->assertSame([], $page->json('props.tables'));
    }

    public function test_views_and_publish_tags_are_registered(): void
    {
        $this->assertTrue(View::exists('quaestor::app'), 'the quaestor view namespace must be registered');

        foreach (['quaestor-config', 'quaestor-assets', 'quaestor-views'] as $tag) {
            $paths = ServiceProvider::pathsToPublish(QuaestorServiceProvider::class, $tag);
            $this->assertNotEmpty($paths, "publish tag $tag must be registered");
        }

        $assets = ServiceProvider::pathsToPublish(QuaestorServiceProvider::class, 'quaestor-assets');
        $this->assertContains(realpath(__DIR__ . '/../../ui/dist'), array_map('realpath', array_keys($assets)));
    }

    public function test_contract_version_is_shared_with_inertia(): void
    {
        $this->assertSame(Contract::VERSION, Inertia::getShared('contractVersion'));
    }

    /** @return list<string> */
    private function routeUris(): array
    {
        return array_map(fn (LaravelRoute $route) => $route->uri(), Route::getRoutes()->getRoutes());
    }

    private function route(string $method, string $uri): ?LaravelRoute
    {
        foreach (Route::getRoutes()->getRoutes() as $route) {
            if ($route->uri() === $uri && in_array($method, $route->methods(), true)) {
                return $route;
            }
        }

        return null;
    }
}
