<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Symfony\Component\HttpFoundation\BinaryFileResponse;

/**
 * The asset route serves the bundled UI from ui/dist through a real HTTP
 * kernel - and only files inside that directory.
 */
class AssetRouteTest extends TestCase
{
    private function dist(): string
    {
        return realpath(__DIR__ . '/../../ui/dist');
    }

    public function test_serves_bundled_files(): void
    {
        foreach (['style.css', 'quaestor-ui.js', 'fonts/geist-latin-wght-normal.woff2'] as $file) {
            $response = $this->get('/_quaestor/assets/' . $file);

            $response->assertOk();
            $this->assertInstanceOf(BinaryFileResponse::class, $response->baseResponse);
            $this->assertSame(
                realpath($this->dist() . '/' . $file),
                $response->baseResponse->getFile()->getPathname(),
                $file . ' must be served from ui/dist'
            );
            $this->assertSame(
                file_get_contents($this->dist() . '/' . $file),
                file_get_contents($response->baseResponse->getFile()->getPathname())
            );
        }
    }

    public function test_rejects_traversal_and_missing_files(): void
    {
        // The traversal targets exist on disk (package sources/composer.json),
        // so only the containment check can reject them.
        foreach ([
            '/_quaestor/assets/../composer.json',
            '/_quaestor/assets/../src/QuaestorServiceProvider.php',
            '/_quaestor/assets/%2e%2e/composer.json',
            '/_quaestor/assets/..%2Fcomposer.json',
            '/_quaestor/assets/fonts/..%2F..%2Fcomposer.json',
            '/_quaestor/assets/fonts/missing.woff2',
            '/_quaestor/assets/',
        ] as $uri) {
            $this->get($uri)->assertNotFound();
        }
    }
}
