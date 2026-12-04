<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/../src/SchemaLoader.php';

use Quaestor\LaravelPhp\SchemaLoader;

$tmp = sys_get_temp_dir() . '/quaestor-october-' . bin2hex(random_bytes(4));
mkdir($tmp);
file_put_contents($tmp . '/activators.yaml', <<<'YAML'
resource: activators
table: todos
label: Activators
modelClass: Todos\Models\Todo
requiredPermissions: [todos.todos.*]
customMessages: { flashSave: Saved, flashDelete: Deleted, notFound: Missing }
list:
  recordsPerPage: 20
  perPageOptions: [10, 20, 50]
  noRecordsMessage: No records
  recordUrl: todos/feedactivator/update/:id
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
      options: { feed: Feed, relax: Relax }
    numbers:
      type: repeater
      form: { fields: { value: { type: number } } }
YAML
);

$loader = new SchemaLoader($tmp);
$resources = $loader->load();
$r = $resources['activators'];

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
assert($fields['name']['options'] === ['feed' => 'Feed', 'relax' => 'Relax'] || $fields['name']['options'] === [['value'=>'feed','label'=>'Feed'],['value'=>'relax','label'=>'Relax']]);
assert($fields['numbers']['form']['value']['type'] === 'number');

echo "OK\n";
