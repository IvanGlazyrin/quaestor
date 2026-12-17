<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/../src/QueryBuilder.php';

use Quaestor\LaravelPhp\QueryBuilder;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

$res = [
    'table' => 'todos',
    'form' => [
        'fields' => [
            'title' => ['type' => 'text'],
            'slug' => ['type' => 'text', 'readonly' => true],
            'token' => ['type' => 'text', 'readOnly' => true],
            'computed' => ['type' => 'number', 'disabled' => true],
            'intro' => ['type' => 'section'],
            'footer' => ['type' => 'partial'],
            'meta' => ['type' => 'repeater', 'form' => ['fields' => ['value' => ['type' => 'number']]]],
            'relation.name' => ['type' => 'text'],
            'plain' => 'text',
        ],
        'tabs' => [
            'main' => ['body' => ['type' => 'textarea']],
        ],
    ],
];

$cols = QueryBuilder::safeColumns($res);

// Writable data fields survive (including nested repeater columns and tabs).
assert(isset($cols['title']), 'title must be writable');
assert(isset($cols['meta']), 'repeater column must be writable');
assert(isset($cols['plain']), 'scalar shorthand field must be writable');
assert(isset($cols['body']), 'tab fields must be flattened');

// Read-only/disabled fields and non-data widgets are excluded from writes,
// matching the Go adapter's isDataField.
assert(! isset($cols['slug']), 'readonly field must not be writable');
assert(! isset($cols['token']), 'readOnly field must not be writable');
assert(! isset($cols['computed']), 'disabled field must not be writable');
assert(! isset($cols['intro']), 'section is not a data field');
assert(! isset($cols['footer']), 'partial is not a data field');
assert(! isset($cols['relation.name']), 'dotted keys are never columns');

// isDataField is the shared predicate.
assert(QueryBuilder::isDataField(['type' => 'text']) === true);
assert(QueryBuilder::isDataField('text') === true);
assert(QueryBuilder::isDataField(['type' => 'text', 'readonly' => true]) === false);
assert(QueryBuilder::isDataField(['type' => 'text', 'disabled' => true]) === false);
assert(QueryBuilder::isDataField(['type' => 'section']) === false);

echo "OK\n";
