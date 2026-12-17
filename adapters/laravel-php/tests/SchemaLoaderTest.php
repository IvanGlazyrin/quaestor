<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/../src/SchemaLoader.php';

use Quaestor\LaravelPhp\SchemaLoader;
use Symfony\Component\Yaml\Yaml;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

/*
 * Minimal YAML subset parser for the shared fixture: block mappings, inline
 * maps/sequences and plain scalars. It only exists because symfony/yaml is not
 * installed in every environment; the fixture stays inside this subset.
 */
function fixtureYamlParse(string $yaml): array
{
    $lines = preg_split('/\R/', $yaml) ?: [];
    $pos = 0;
    return fixtureYamlBlock($lines, $pos, 0);
}

function fixtureYamlIndent(string $line): int
{
    return strlen($line) - strlen(ltrim($line, ' '));
}

function fixtureYamlBlock(array $lines, int &$pos, int $indent): array
{
    $out = [];
    $count = count($lines);
    while ($pos < $count) {
        $line = $lines[$pos];
        $trimmed = trim($line);
        if ($trimmed === '' || str_starts_with($trimmed, '#')) {
            $pos++;
            continue;
        }
        $current = fixtureYamlIndent($line);
        if ($current < $indent) {
            break;
        }
        if ($current > $indent) {
            throw new RuntimeException('unexpected indentation at line ' . ($pos + 1));
        }
        $colon = strpos($trimmed, ':');
        if ($colon === false) {
            throw new RuntimeException('unsupported YAML at line ' . ($pos + 1) . ': ' . $trimmed);
        }
        $key = trim(substr($trimmed, 0, $colon));
        $rest = trim(substr($trimmed, $colon + 1));
        $pos++;
        if ($rest === '') {
            $peek = $pos;
            while ($peek < $count && trim($lines[$peek]) === '') {
                $peek++;
            }
            if ($peek < $count && fixtureYamlIndent($lines[$peek]) > $current) {
                $out[$key] = fixtureYamlBlock($lines, $pos, fixtureYamlIndent($lines[$peek]));
            } else {
                $out[$key] = null;
            }
            continue;
        }
        $out[$key] = fixtureYamlScalar($rest);
    }
    return $out;
}

function fixtureYamlScalar(string $raw): mixed
{
    $value = trim($raw);
    if ($value === '' || $value === 'null' || $value === '~') {
        return null;
    }
    if ($value === 'true') {
        return true;
    }
    if ($value === 'false') {
        return false;
    }
    if (str_starts_with($value, '{') && str_ends_with($value, '}')) {
        $out = [];
        foreach (fixtureYamlSplitFlow(substr($value, 1, -1)) as $pair) {
            $colon = strpos($pair, ':');
            if ($colon === false) {
                throw new RuntimeException('unsupported flow map entry: ' . $pair);
            }
            $out[trim(substr($pair, 0, $colon))] = fixtureYamlScalar(substr($pair, $colon + 1));
        }
        return $out;
    }
    if (str_starts_with($value, '[') && str_ends_with($value, ']')) {
        $inner = trim(substr($value, 1, -1));
        return $inner === '' ? [] : array_map('fixtureYamlScalar', fixtureYamlSplitFlow($inner));
    }
    if (preg_match('/^-?\d+$/', $value)) {
        return (int) $value;
    }
    if (preg_match('/^-?\d+\.\d+$/', $value)) {
        return (float) $value;
    }
    if ((str_starts_with($value, '"') && str_ends_with($value, '"'))
        || (str_starts_with($value, "'") && str_ends_with($value, "'"))) {
        return substr($value, 1, -1);
    }
    return $value;
}

function fixtureYamlSplitFlow(string $inner): array
{
    $parts = [];
    $buffer = '';
    $depth = 0;
    $quote = null;
    $length = strlen($inner);
    for ($i = 0; $i < $length; $i++) {
        $char = $inner[$i];
        if ($quote !== null) {
            $buffer .= $char;
            if ($char === $quote) {
                $quote = null;
            }
            continue;
        }
        if ($char === '"' || $char === "'") {
            $quote = $char;
            $buffer .= $char;
            continue;
        }
        if ($char === '{' || $char === '[') {
            $depth++;
        } elseif ($char === '}' || $char === ']') {
            $depth--;
        } elseif ($char === ',' && $depth === 0) {
            $parts[] = trim($buffer);
            $buffer = '';
            continue;
        }
        $buffer .= $char;
    }
    if (trim($buffer) !== '') {
        $parts[] = trim($buffer);
    }
    return $parts;
}

/* ---- shared fixture: the YAML the TS and Go tests normalize too ---- */

$fixtureDir = __DIR__ . '/../../../spec/fixtures';
$input = fixtureYamlParse(file_get_contents($fixtureDir . '/october-normalization.yaml'));
$expected = json_decode(file_get_contents($fixtureDir . '/october-normalization.expected.json'), true);

function fixtureNullString(mixed $value): ?string
{
    if ($value === null) return null;
    $string = is_string($value) ? $value : (string) $value;
    return $string === '' ? null : $string;
}

/** Canonical field projection shared with the TS and Go fixture tests. */
function fixtureProjectField(array $field): array
{
    $form = $field['form'] ?? null;
    return [
        'type' => (string) ($field['type'] ?? ''),
        'span' => fixtureNullString($field['span'] ?? null),
        'readOnly' => ($field['readOnly'] ?? false) === true,
        'readonly' => ($field['readonly'] ?? false) === true,
        'required' => ($field['required'] ?? false) === true,
        'disabled' => ($field['disabled'] ?? false) === true,
        'rules' => fixtureNullString($field['rules'] ?? null),
        'options' => is_array($field['options'] ?? null) ? $field['options'] : null,
        'mode' => fixtureNullString($field['mode'] ?? null),
        'format' => fixtureNullString($field['format'] ?? null),
        'placeholder' => fixtureNullString($field['placeholder'] ?? null),
        'hint' => fixtureNullString($field['hint'] ?? null),
        'path' => fixtureNullString($field['path'] ?? null),
        'labelField' => fixtureNullString($field['labelField'] ?? null),
        'nameFrom' => fixtureNullString($field['nameFrom'] ?? null),
        'tab' => fixtureNullString($field['tab'] ?? null),
        'tabSuffix' => ($field['tabSuffix'] ?? false) === true,
        'vendor' => ($field['vendor'] ?? false) === true,
        'customSuffix' => fixtureNullString($field['customSuffix'] ?? null),
        'hiddenOnCreate' => ($field['hiddenOnCreate'] ?? false) === true,
        'hiddenOnUpdate' => ($field['hiddenOnUpdate'] ?? false) === true,
        'createOnly' => ($field['createOnly'] ?? false) === true,
        'updateOnly' => ($field['updateOnly'] ?? false) === true,
        'label' => fixtureNullString($field['label'] ?? null),
        'default' => $field['default'] ?? null,
        'hidden' => ($field['hidden'] ?? false) === true,
        'cssClass' => fixtureNullString($field['cssClass'] ?? null),
        'comment' => fixtureNullString($field['comment'] ?? null),
        'commentAbove' => fixtureNullString($field['commentAbove'] ?? null),
        'collapsible' => ($field['collapsible'] ?? false) === true,
        'collapsed' => ($field['collapsed'] ?? false) === true,
        'dependsOn' => $field['dependsOn'] ?? null,
        'trigger' => $field['trigger'] ?? null,
        'optionsSource' => fixtureNullString($field['optionsSource'] ?? null),
        'relation' => fixtureNullString($field['relation'] ?? null),
        'model' => fixtureNullString($field['model'] ?? null),
        'valueField' => fixtureNullString($field['valueField'] ?? null),
        'multiple' => ($field['multiple'] ?? false) === true,
        'form' => is_array($form) ? fixtureProjectForm($form) : null,
        'minItems' => $field['minItems'] ?? null,
        'maxItems' => $field['maxItems'] ?? null,
        'min' => $field['min'] ?? null,
        'max' => $field['max'] ?? null,
        'step' => $field['step'] ?? null,
        'accept' => fixtureNullString($field['accept'] ?? null),
        'maxSize' => $field['maxSize'] ?? null,
        'disk' => fixtureNullString($field['disk'] ?? null),
        'uploadUrl' => fixtureNullString($field['uploadUrl'] ?? null),
        'widget' => fixtureNullString($field['widget'] ?? null),
        'props' => is_array($field['props'] ?? null) ? $field['props'] : null,
        'prompt' => fixtureNullString($field['prompt'] ?? null),
        'emptyOption' => fixtureNullString($field['emptyOption'] ?? null),
        'orderBy' => fixtureNullString($field['orderBy'] ?? null),
        'scope' => fixtureNullString($field['scope'] ?? null),
        'size' => $field['size'] ?? null,
        'language' => fixtureNullString($field['language'] ?? null),
        'html' => fixtureNullString($field['html'] ?? null),
        'attributes' => is_array($field['attributes'] ?? null) ? $field['attributes'] : null,
        'modelClass' => fixtureNullString($field['modelClass'] ?? null),
        'relationManager' => is_array($field['relationManager'] ?? null) ? $field['relationManager'] : null,
    ];
}

function fixtureProjectForm(array $fields): array
{
    $out = [];
    foreach ($fields as $name => $field) {
        $out[$name] = fixtureProjectField(is_array($field) ? $field : []);
    }
    return $out;
}

/** Canonical filter projection shared with the TS and Go fixture tests. */
function fixtureProjectFilters(?array $filters): ?array
{
    if (!$filters) return null;
    $out = [];
    foreach ($filters as $filter) {
        $out[] = [
            'name' => fixtureNullString($filter['name'] ?? null),
            'type' => fixtureNullString($filter['type'] ?? null),
            'label' => fixtureNullString($filter['label'] ?? null),
            'default' => $filter['default'] ?? null,
            'options' => is_array($filter['options'] ?? null) ? $filter['options'] : null,
            'scope' => fixtureNullString($filter['scope'] ?? null),
            'labelField' => fixtureNullString($filter['labelField'] ?? null),
            'nameFrom' => fixtureNullString($filter['nameFrom'] ?? null),
            'filters' => fixtureProjectFilters($filter['filters'] ?? null),
        ];
    }
    return $out;
}

/** Order-insensitive map keys, order-preserving lists, strict JSON types. */
function fixtureCanonical(mixed $value): mixed
{
    if (!is_array($value)) return $value;
    $out = [];
    foreach ($value as $key => $item) $out[$key] = fixtureCanonical($item);
    if (!array_is_list($out)) ksort($out);
    return $out;
}

$loader = new SchemaLoader(__DIR__);
$normalized = $loader->normalizeResource($input);
$messages = $normalized['customMessages'] ?? [];
$actual = [
    'form' => ['fields' => array_map('fixtureProjectField', $normalized['form']['fields'])],
    'list' => ['filters' => fixtureProjectFilters($normalized['list']['filters'] ?? null)],
    'customMessages' => [
        'notFound' => (string) ($messages['notFound'] ?? ''),
        'flashSave' => (string) ($messages['flashSave'] ?? ''),
        'flashCreate' => (string) ($messages['flashCreate'] ?? ''),
        'flashUpdate' => (string) ($messages['flashUpdate'] ?? ''),
        'flashDelete' => (string) ($messages['flashDelete'] ?? ''),
    ],
];
$actualJson = json_encode(fixtureCanonical($actual));
$expectedJson = json_encode(fixtureCanonical($expected));
if ($actualJson !== $expectedJson) {
    throw new RuntimeException("fixture mismatch\n got: {$actualJson}\nwant: {$expectedJson}");
}

/* ---- list.scopes is an alias for list.filters (filters wins when both exist) ---- */

$scoped = $loader->normalizeResource([
    'resource' => 'scoped',
    'table' => 'scoped',
    'label' => 'Scoped',
    'list' => ['scopes' => ['status' => ['type' => 'switch', 'label' => 'Status']]],
]);
assert(($scoped['list']['filters'][0]['name'] ?? null) === 'status');
assert(($scoped['list']['filters'][0]['type'] ?? null) === 'switch');

$bothAliases = $loader->normalizeResource([
    'resource' => 'scoped',
    'table' => 'scoped',
    'label' => 'Scoped',
    'list' => [
        'filters' => ['grouped' => ['label' => 'Grouped']],
        'scopes' => ['ignored' => ['type' => 'text']],
    ],
]);
assert(($bothAliases['list']['filters'][0]['name'] ?? null) === 'grouped');

/* ---- SchemaLoader::load() aliases + cache (needs symfony/yaml) ---- */

if (class_exists(Yaml::class)) {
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

    $resources = (new SchemaLoader($tmp))->load();
    $r = $resources['todos'];

    assert($r['modelClass'] === 'Todos\Models\Todo');
    assert($r['list']['perPage'] === 20);
    assert($r['list']['recordsPerPage'] === 20);
    assert($r['list']['defaultSort']['field'] === 'created_at');
    assert($r['list']['defaultSort']['dir'] === 'desc');
    $fields = $r['form']['fields'];
    assert(isset($fields['name']) && !isset($fields['name@update']));
    assert($fields['name']['type'] === 'select');
    // `span: auto` is a valid contract span and stays lossless.
    assert($fields['name']['span'] === 'auto');
    // `@update` suffix semantics survive the strip.
    assert($fields['name']['hiddenOnCreate'] === true);
    assert($fields['name']['updateOnly'] === true);
    assert(($fields['name']['hiddenOnUpdate'] ?? false) === false);
    assert(($fields['name']['createOnly'] ?? false) === false);
    assert($fields['name']['readonly'] === false);
    assert($fields['name']['readOnly'] === false);
    assert(str_contains($fields['name']['rules'] ?? '', 'required'));
    assert($fields['name']['options'] === [
        ['value' => 'open', 'label' => 'Open'],
        ['value' => 'done', 'label' => 'Done'],
    ]);
    assert($fields['numbers']['form']['value']['type'] === 'number');

    // get() caches parsed resources in non-dev mode (no re-parse on every access)...
    $loader = new SchemaLoader($tmp);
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
    assert((new SchemaLoader($tmp, true))->navigation()[0]['items'][0]['label'] === 'Again');

    array_map('unlink', glob($tmp . '/*'));
    rmdir($tmp);
} else {
    fwrite(STDERR, "note: symfony/yaml not installed; skipping SchemaLoader::load() aliases/cache test\n");
}

echo "OK\n";
