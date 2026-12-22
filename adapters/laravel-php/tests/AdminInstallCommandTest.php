<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/AdminInstallCommand.php';

use Quaestor\LaravelPhp\AdminInstallCommand;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

$tmp = sys_get_temp_dir() . '/quaestor-install-' . bin2hex(random_bytes(4));
mkdir($tmp);
$GLOBALS['quaestor_test_config'] = ['quaestor.resources_path' => $tmp];

$command = new AdminInstallCommand();
assert($command->handle() === 0);

// resources_path comes from config, not a hardcoded base_path().
assert(is_file($tmp . '/todos.yaml'), 'the example resource must be scaffolded into the configured directory');

// The example is scaffolded once and never overwritten.
$before = file_get_contents($tmp . '/todos.yaml');
assert($command->handle() === 0);
assert(file_get_contents($tmp . '/todos.yaml') === $before, 'an existing resource must not be overwritten');

// The adapter ships the served UI bundle and the package root view, so
// install publishes both. Assets are refreshed (--force); views only fill
// missing files so app customizations survive.
assert(is_dir(__DIR__ . '/../ui/dist'), 'ui/dist must be shipped (run: node scripts/sync-ui-assets.mjs --target=php)');
$tags = [];
foreach (\Illuminate\Console\Command::$calls as [$command, $arguments]) {
    assert($command === 'vendor:publish', 'admin:install only runs vendor:publish, got ' . $command);
    $tags[] = $arguments['--tag'] ?? null;
    if (($arguments['--tag'] ?? null) === 'quaestor-assets') {
        assert(($arguments['--force'] ?? false) === true, 'UI assets must be refreshed on install');
    }
}
assert(in_array('quaestor-assets', $tags, true), 'admin:install must publish the UI assets');
assert(in_array('quaestor-views', $tags, true), 'admin:install must publish the root view');

unlink($tmp . '/todos.yaml');
rmdir($tmp);

echo "OK\n";
