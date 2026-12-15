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

$loader = new SchemaLoader(__DIR__);
$normalized = $loader->normalizeResource($input);
$fields = $normalized['form']['fields'];

foreach ($expected['form']['fields'] as $name => $want) {
    assert(isset($fields[$name]));
    foreach ($want as $key => $value) {
        // Absent boolean flags mean false (same as the Go struct zero value).
        $got = array_key_exists($key, $fields[$name]) ? $fields[$name][$key] : false;
        assert($got === $value);
    }
}
foreach (['slug@update', 'published@create', 'meta@tab', 'hero@vendor'] as $suffixed) {
    assert(!isset($fields[$suffixed]));
}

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
