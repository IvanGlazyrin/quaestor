<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/../src/SchemaLoader.php';

use Quaestor\LaravelPhp\SchemaLoader;

$tmp = sys_get_temp_dir() . '/quaestor-october-' . bin2hex(random_bytes(4));
mkdir($tmp);
file_put_contents($tmp . '/todos.yaml', <<<'YAML'
resource: todos
table: todos
label: Todos
modelClass: Todos\Models\Todo
requiredPermissions: [todos.todos.*]
customMessages: { flashSave: Saved, flashDelete: Deleted, notFound: Missing }
list:
  recordsPerPage: 20
  perPageOptions: [10, 20, 50]
  noRecordsMessage: No records
  recordUrl: todos/todo/update/:id
  defaultSort: { column: created_at, direction: desc }
  columns:
    name@update: { type: dropdown, span: auto }
form:
  fields:
    name@update:
      type: dropdown
      span: auto
      readOnly: false
      required: true
      options: { open: Open, done: Done }
    numbers:
      type: repeater
      form: { fields: { value: { type: number } } }
YAML
);

$loader = new SchemaLoader($tmp);
$resources = $loader->load();
$r = $resources['todos'];

assert($r['modelClass'] === 'Todos\Models\Todo');
assert($r['list']['perPage'] === 20);
assert($r['list']['recordsPerPage'] === 20);
assert($r['list']['defaultSort']['field'] === 'created_at');
assert($r['list']['defaultSort']['dir'] === 'desc');
$fields = $r['form']['fields'];
assert(isset($fields['name']) && !isset($fields['name@update']));
assert($fields['name']['type'] === 'select');
assert($fields['name']['span'] === 'adaptive');
assert($fields['name']['readonly'] === false);
assert($fields['name']['readOnly'] === false);
assert(str_contains($fields['name']['rules'] ?? '', 'required'));
assert($fields['name']['options'] === ['open' => 'Open', 'done' => 'Done'] || $fields['name']['options'] === [['value'=>'done','label'=>'Done'],['value'=>'open','label'=>'Open']]);
assert($fields['numbers']['form']['value']['type'] === 'number');

// get() caches parsed resources in non-dev mode (no re-parse on every access)...
$loader->get('todos');
file_put_contents($tmp . '/todos.yaml', str_replace('label: Todos', 'label: Changed', file_get_contents($tmp . '/todos.yaml')));
assert($loader->get('todos')['label'] === 'Todos');

// ...dev mode re-scans on every access (hot-reload)...
$dev = new SchemaLoader($tmp, true);
assert($dev->get('todos')['label'] === 'Changed');

// ...and an explicit load() always reads from disk.
assert($loader->load()['todos']['label'] === 'Changed');

// navigation() uses the same cache.
file_put_contents($tmp . '/todos.yaml', str_replace('label: Changed', 'label: Again', file_get_contents($tmp . '/todos.yaml')));
assert($loader->navigation()[0]['items'][0]['label'] === 'Changed');
$devNavigation = new SchemaLoader($tmp, true);
assert($devNavigation->navigation()[0]['items'][0]['label'] === 'Again');

array_map('unlink', glob($tmp . '/*'));
rmdir($tmp);

echo "OK\n";
