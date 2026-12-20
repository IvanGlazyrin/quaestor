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

// The adapter ships no ui/dist bundle (UI-1 is a separate wave): publishing
// must be skipped with a message instead of being attempted blindly.
if (is_dir(__DIR__ . '/../ui/dist')) {
    assert(\Illuminate\Console\Command::$calls !== [], 'an existing UI bundle must be published');
} else {
    assert(\Illuminate\Console\Command::$calls === [], 'missing UI assets must skip the publish call');
    assert(in_array('warn', array_column(\Illuminate\Console\Command::$output, 0), true), 'the skip must be reported');
}

unlink($tmp . '/todos.yaml');
rmdir($tmp);

echo "OK\n";
