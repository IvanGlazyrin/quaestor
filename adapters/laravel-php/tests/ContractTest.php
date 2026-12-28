<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/Contract.php';
require_once __DIR__ . '/../src/RelationContext.php';
require_once __DIR__ . '/../src/RelationRepository.php';
require_once __DIR__ . '/../src/AdminController.php';
require_once __DIR__ . '/../src/QuaestorServiceProvider.php';

use Quaestor\LaravelPhp\AdminController;
use Quaestor\LaravelPhp\Contract;
use Quaestor\LaravelPhp\QuaestorServiceProvider;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

// Cross-language sync: the TS contract is the single source of the number.
$spec = file_get_contents(__DIR__ . '/../../../spec/inertia-contract.ts');
preg_match('/CONTRACT_VERSION\s*=\s*(\d+)/', $spec, $matches);
assert(isset($matches[1]), 'CONTRACT_VERSION must be declared in spec/inertia-contract.ts');
assert((int) $matches[1] === Contract::VERSION, 'PHP contract version must match the TS contract');

// Contract::props attaches the version and never lets the payload override it.
$props = Contract::props(['resource' => 'todos']);
assert($props['contractVersion'] === 1, 'contract version must be the pinned literal 1');
assert($props['resource'] === 'todos', 'payload keys are preserved');
assert(Contract::props(['contractVersion' => 99])['contractVersion'] === 1, 'payload must not override the contract version');

// AdminController::shared() uses the same helper for every Inertia render.
$rc = new ReflectionClass(AdminController::class);
$controller = $rc->newInstanceWithoutConstructor();
$shared = $rc->getMethod('shared');
$shared->setAccessible(true);
$payload = $shared->invoke($controller, ['x' => 1]);
assert($payload['contractVersion'] === Contract::VERSION, 'AdminController shared props carry the contract version');
assert($payload['x'] === 1, 'AdminController shared props keep the page payload');

// The dev-only Builder page is an Inertia render too: it must carry the version.
if (! function_exists('inertia')) {
    function inertia($component, $props = [])
    {
        $GLOBALS['quaestor_inertia_calls'][] = [$component, $props];

        return ['component' => $component, 'props' => $props];
    }
}
$app = new class {
    public function environment($environments = null)
    {
        return 'local';
    }

    public function runningInConsole()
    {
        return false;
    }
};
$provider = new QuaestorServiceProvider($app);
$handler = (new ReflectionClass($provider))->getMethod('handler');
$handler->setAccessible(true);
$render = $handler->invoke($provider, 'builder');
$render();
$call = $GLOBALS['quaestor_inertia_calls'][0] ?? null;
assert($call !== null && $call[0] === 'Builder', 'Builder page must render through inertia');
assert($call[1]['contractVersion'] === Contract::VERSION, 'Builder props must carry the contract version');

echo "OK\n";
