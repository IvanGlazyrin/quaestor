<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Inertia\ServiceProvider as InertiaServiceProvider;
use Orchestra\Testbench\TestCase as BaseTestCase;
use Quaestor\LaravelPhp\QuaestorServiceProvider;

/**
 * Real-framework integration base: Testbench boots a full Laravel app with
 * the package provider (and Inertia's, as a host app would) instead of the
 * ad-hoc shims in tests/FrameworkShim.php.
 */
abstract class TestCase extends BaseTestCase
{
    /** @return array<int,class-string> */
    protected function getPackageProviders($app): array
    {
        return [
            InertiaServiceProvider::class,
            QuaestorServiceProvider::class,
        ];
    }

    protected function defineEnvironment($app): void
    {
        // The fixture schema stands in for the host app's admin/resources.
        $app['config']->set('quaestor.resources_path', __DIR__ . '/../fixtures/resources');

        // Testbench ships a sqlite :memory: connection; be explicit so the
        // tests do not depend on the skeleton defaults.
        $app['config']->set('database.default', 'testing');
        $app['config']->set('database.connections.testing', [
            'driver' => 'sqlite',
            'database' => ':memory:',
            'prefix' => '',
            'foreign_key_constraints' => false,
        ]);
    }

    /** GET as an Inertia visit, so the page comes back as JSON props. */
    protected function inertiaGet(string $uri): \Illuminate\Testing\TestResponse
    {
        return $this->withHeader('X-Inertia', 'true')->get($uri);
    }
}
