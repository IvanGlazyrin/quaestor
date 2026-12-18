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

function fixtureZeroToNull(mixed $value): mixed
{
    if ($value === null || $value === 0 || $value === 0.0) return null;
    return $value;
}

function fixtureBoolOrNull(mixed $value): ?bool
{
    return $value === null ? null : (bool) $value;
}

function fixtureListOrNull(mixed $value): ?array
{
    if (!is_array($value) || $value === []) return null;
    return array_values($value);
}

/**
 * FieldSchema keys that exist in the contract but cannot be emitted by the Go
 * reference adapter (no struct field in adapters/laravel-go/schema.go), so the
 * shared fixture cannot compare them. The contract check below keeps the list
 * honest instead of letting excluded keys rot.
 */
$contractOnlyFieldKeys = [
    'comment', // Go only represents commentAbove
    'relationSearchUrl',
    'sortableItems',
    'conditions',
    'valueFrom',
    'select',
    'clickable',
    'nested',
    'useTabs',
    'style',
    'placement',
    'groups',
    'deferredBinding',
    'pivot',
];

/** FormPageConfig keys without a Go FormPage struct field (contract-only). */
$contractOnlyFormPageKeys = [
    'flashSave', // page-level flash fields live only in customMessages
    'flashDelete',
    'notFound',
    'close',
    'refresh',
    'context',
];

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
        'options' => fixtureListOrNull($field['options'] ?? null),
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
        'form' => is_array($form) && $form !== [] ? fixtureProjectForm($form) : null,
        'minItems' => fixtureZeroToNull($field['minItems'] ?? null),
        'maxItems' => fixtureZeroToNull($field['maxItems'] ?? null),
        'min' => $field['min'] ?? null,
        'max' => $field['max'] ?? null,
        'step' => $field['step'] ?? null,
        'accept' => fixtureNullString($field['accept'] ?? null),
        'maxSize' => fixtureZeroToNull($field['maxSize'] ?? null),
        'disk' => fixtureNullString($field['disk'] ?? null),
        'uploadUrl' => fixtureNullString($field['uploadUrl'] ?? null),
        'widget' => fixtureNullString($field['widget'] ?? null),
        'props' => is_array($field['props'] ?? null) && ($field['props'] ?? []) !== [] ? $field['props'] : null,
        'prompt' => fixtureNullString($field['prompt'] ?? null),
        'emptyOption' => fixtureNullString($field['emptyOption'] ?? null),
        'orderBy' => fixtureNullString($field['orderBy'] ?? null),
        'scope' => fixtureNullString($field['scope'] ?? null),
        'size' => $field['size'] ?? null,
        'language' => fixtureNullString($field['language'] ?? null),
        'html' => fixtureNullString($field['html'] ?? null),
        'attributes' => is_array($field['attributes'] ?? null) && ($field['attributes'] ?? []) !== [] ? $field['attributes'] : null,
        'modelClass' => fixtureNullString($field['modelClass'] ?? null),
        'relationManager' => is_array($field['relationManager'] ?? null) && ($field['relationManager'] ?? []) !== [] ? $field['relationManager'] : null,
    ];
}

function fixtureProjectForm(?array $fields): ?array
{
    if (!$fields) return null;
    $out = [];
    foreach ($fields as $name => $field) {
        $out[$name] = fixtureProjectField(is_array($field) ? $field : []);
    }
    return $out;
}

function fixtureProjectTabs(?array $tabs): ?array
{
    if (!$tabs) return null;
    $out = [];
    foreach ($tabs as $tab => $fields) {
        $out[$tab] = fixtureProjectForm(is_array($fields) ? $fields : []);
    }
    return $out;
}

/** Canonical form projection: fields + both tab maps. */
function fixtureProjectFormSchema(?array $form): ?array
{
    if (!is_array($form)) return null;
    return [
        'fields' => fixtureProjectForm($form['fields'] ?? []),
        'tabs' => fixtureProjectTabs($form['tabs'] ?? []),
        'secondaryTabs' => fixtureProjectTabs($form['secondaryTabs'] ?? []),
    ];
}

/** Canonical customMessages projection (top-level and per FormPage). */
function fixtureProjectMessages(?array $messages): array
{
    $messages ??= [];
    return [
        'notFound' => fixtureNullString($messages['notFound'] ?? null),
        'flashSave' => fixtureNullString($messages['flashSave'] ?? null),
        'flashCreate' => fixtureNullString($messages['flashCreate'] ?? null),
        'flashUpdate' => fixtureNullString($messages['flashUpdate'] ?? null),
        'flashDelete' => fixtureNullString($messages['flashDelete'] ?? null),
    ];
}

/** Canonical design projection: the full Go FormDesign surface. */
function fixtureProjectDesign(mixed $design): array
{
    $design = is_array($design) ? $design : [];
    return [
        'displayMode' => fixtureNullString($design['displayMode'] ?? null),
        'horizontalMode' => ($design['horizontalMode'] ?? false) === true,
        'surveyMode' => ($design['surveyMode'] ?? false) === true,
        'size' => $design['size'] ?? null,
        'sidebarSize' => fixtureZeroToNull($design['sidebarSize'] ?? null),
        'secondaryLabel' => fixtureNullString($design['secondaryLabel'] ?? null),
        'changeMonitor' => ($design['changeMonitor'] ?? false) === true,
    ];
}

/** Canonical FormPage projection: every key the Go FormPage can emit. */
function fixtureProjectFormPage(mixed $page): ?array
{
    if (!is_array($page)) return null;
    return [
        'title' => fixtureNullString($page['title'] ?? null),
        'redirect' => fixtureNullString($page['redirect'] ?? null),
        'redirectClose' => fixtureNullString($page['redirectClose'] ?? null),
        'form' => fixtureProjectFormSchema(is_array($page['form'] ?? null) ? $page['form'] : null),
        'customMessages' => fixtureProjectMessages(is_array($page['customMessages'] ?? null) ? $page['customMessages'] : null),
        'design' => fixtureProjectDesign($page['design'] ?? null),
    ];
}

function fixtureProjectPermissions(mixed $permissions): array
{
    $permissions = is_array($permissions) ? $permissions : [];
    $out = [];
    foreach (['view', 'manage', 'modelView', 'modelCreate', 'modelUpdate', 'modelDelete'] as $key) {
        $out[$key] = fixtureNullString($permissions[$key] ?? null);
    }
    return $out;
}

function fixtureProjectNavigation(mixed $navigation): array
{
    $navigation = is_array($navigation) ? $navigation : [];
    return [
        'group' => fixtureNullString($navigation['group'] ?? null),
        'order' => fixtureZeroToNull($navigation['order'] ?? null),
        'hidden' => ($navigation['hidden'] ?? false) === true,
        'url' => fixtureNullString($navigation['url'] ?? null),
    ];
}

function fixtureProjectSort(mixed $sort): ?array
{
    if (!is_array($sort)) return null;
    return [
        'field' => fixtureNullString($sort['field'] ?? null),
        'dir' => fixtureNullString($sort['dir'] ?? null),
        'column' => fixtureNullString($sort['column'] ?? null),
        'direction' => fixtureNullString($sort['direction'] ?? null),
    ];
}

/** Canonical column projection: the full Go Column struct surface. */
function fixtureProjectColumn(array $column): array
{
    return [
        'name' => fixtureNullString($column['name'] ?? null),
        'label' => fixtureNullString($column['label'] ?? null),
        'type' => fixtureNullString($column['type'] ?? null),
        'sortable' => ($column['sortable'] ?? false) === true,
        'searchable' => ($column['searchable'] ?? false) === true,
        'renderer' => fixtureNullString($column['renderer'] ?? null),
        'relation' => fixtureNullString($column['relation'] ?? null),
        'invisible' => ($column['invisible'] ?? false) === true,
        'cssClass' => fixtureNullString($column['cssClass'] ?? null),
        'width' => fixtureNullString($column['width'] ?? null),
        'format' => fixtureNullString($column['format'] ?? null),
        'valueFrom' => fixtureNullString($column['valueFrom'] ?? null),
        'select' => fixtureNullString($column['select'] ?? null),
        'clickable' => ($column['clickable'] ?? false) === true,
        'conditions' => $column['conditions'] ?? null,
        'scope' => fixtureNullString($column['scope'] ?? null),
        'orderBy' => fixtureNullString($column['orderBy'] ?? null),
        'order' => fixtureNullString($column['order'] ?? null),
        'nameFrom' => fixtureNullString($column['nameFrom'] ?? null),
        'path' => fixtureNullString($column['path'] ?? null),
        'currency' => fixtureNullString($column['currency'] ?? null),
        'options' => fixtureListOrNull($column['options'] ?? null),
    ];
}

function fixtureProjectColumns(mixed $columns): ?array
{
    if (!is_array($columns) || $columns === []) return null;
    $out = [];
    foreach ($columns as $column) {
        $out[] = fixtureProjectColumn(is_array($column) ? $column : []);
    }
    return $out;
}

/** Canonical filter projection shared with the TS and Go fixture tests. */
function fixtureProjectFilters(?array $filters): ?array
{
    if (!$filters) return null;
    $out = [];
    foreach ($filters as $filter) {
        $filter = is_array($filter) ? $filter : [];
        $out[] = [
            'name' => fixtureNullString($filter['name'] ?? null),
            'label' => fixtureNullString($filter['label'] ?? null),
            'type' => fixtureNullString($filter['type'] ?? null),
            'model' => fixtureNullString($filter['model'] ?? null),
            'modelClass' => fixtureNullString($filter['modelClass'] ?? null),
            'labelField' => fixtureNullString($filter['labelField'] ?? null),
            'valueField' => fixtureNullString($filter['valueField'] ?? null),
            'nameFrom' => fixtureNullString($filter['nameFrom'] ?? null),
            'options' => fixtureListOrNull($filter['options'] ?? null),
            'emptyOption' => fixtureNullString($filter['emptyOption'] ?? null),
            'scope' => fixtureNullString($filter['scope'] ?? null),
            'default' => $filter['default'] ?? null,
            'conditions' => $filter['conditions'] ?? null,
            'orderBy' => fixtureNullString($filter['orderBy'] ?? null),
            'order' => fixtureNullString($filter['order'] ?? null),
            'filters' => fixtureProjectFilters(is_array($filter['filters'] ?? null) ? $filter['filters'] : null),
        ];
    }
    return $out;
}

/** Canonical list projection: the full Go ListSchema surface. */
function fixtureProjectList(mixed $list): ?array
{
    if (!is_array($list) || $list === []) return null;
    return [
        'defaultSort' => fixtureProjectSort($list['defaultSort'] ?? null),
        'perPage' => fixtureZeroToNull($list['perPage'] ?? null),
        'recordsPerPage' => fixtureZeroToNull($list['recordsPerPage'] ?? null),
        'perPageOptions' => fixtureListOrNull($list['perPageOptions'] ?? null),
        'searchable' => fixtureListOrNull($list['searchable'] ?? null),
        'columns' => fixtureProjectColumns($list['columns'] ?? null),
        'filters' => fixtureProjectFilters(is_array($list['filters'] ?? null) ? $list['filters'] : null),
        'bulkActions' => fixtureListOrNull($list['bulkActions'] ?? null),
        'noRecordsMessage' => fixtureNullString($list['noRecordsMessage'] ?? null),
        'recordUrl' => fixtureNullString($list['recordUrl'] ?? null),
        'recordOnClick' => fixtureNullString($list['recordOnClick'] ?? null),
        'showCheckboxes' => fixtureBoolOrNull($list['showCheckboxes'] ?? null),
        'showSorting' => fixtureBoolOrNull($list['showSorting'] ?? null),
        'showSetup' => fixtureBoolOrNull($list['showSetup'] ?? null),
        'showPageNumbers' => fixtureBoolOrNull($list['showPageNumbers'] ?? null),
        'importable' => ($list['importable'] ?? false) === true,
        'exportable' => ($list['exportable'] ?? false) === true,
        'toolbar' => $list['toolbar'] ?? null,
        'filter' => $list['filter'] ?? null,
        'modelClass' => fixtureNullString($list['modelClass'] ?? null),
        'name' => fixtureNullString($list['name'] ?? null),
        'title' => fixtureNullString($list['title'] ?? null),
        'context' => fixtureNullString($list['context'] ?? null),
    ];
}

/**
 * Canonical resource projection: the whole normalized document restricted to
 * the keys the Go reference adapter can emit. The shared expected JSON is this
 * projection, compared strictly in the TS, Go and PHP tests.
 */
function fixtureProjectResource(array $r): array
{
    return [
        'resource' => fixtureNullString($r['resource'] ?? null),
        'table' => fixtureNullString($r['table'] ?? null),
        'label' => fixtureNullString($r['label'] ?? null),
        'icon' => fixtureNullString($r['icon'] ?? null),
        'name' => fixtureNullString($r['name'] ?? null),
        'modelClass' => fixtureNullString($r['modelClass'] ?? null),
        'defaultRedirect' => fixtureNullString($r['defaultRedirect'] ?? null),
        'requiredPermissions' => fixtureListOrNull($r['requiredPermissions'] ?? null),
        'permissions' => fixtureProjectPermissions($r['permissions'] ?? null),
        'navigation' => fixtureProjectNavigation($r['navigation'] ?? null),
        'design' => fixtureProjectDesign($r['design'] ?? null),
        'create' => fixtureProjectFormPage($r['create'] ?? null),
        'update' => fixtureProjectFormPage($r['update'] ?? null),
        'preview' => fixtureProjectFormPage($r['preview'] ?? null),
        'customMessages' => fixtureProjectMessages(is_array($r['customMessages'] ?? null) ? $r['customMessages'] : null),
        'list' => fixtureProjectList($r['list'] ?? null),
        'form' => fixtureProjectFormSchema(is_array($r['form'] ?? null) ? $r['form'] : null),
    ];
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
$actual = fixtureProjectResource($normalized);
$actualJson = json_encode(fixtureCanonical($actual));
$expectedJson = json_encode(fixtureCanonical($expected));
if ($actualJson !== $expectedJson) {
    throw new RuntimeException("fixture mismatch\n got: {$actualJson}\nwant: {$expectedJson}");
}

/* ---- the exclusion lists must stay in sync with spec/inertia-contract.ts ---- */

/** Explicit members of an interface in the shared contract (index signatures skipped). */
function fixtureContractMembers(string $name): array
{
    $src = file_get_contents(__DIR__ . '/../../../spec/inertia-contract.ts');
    if ($src === false) throw new RuntimeException('contract not readable');
    $start = strpos($src, "export interface {$name} {");
    if ($start === false) throw new RuntimeException("contract interface {$name} not found");
    $end = strpos($src, "\n}", $start);
    if ($end === false) throw new RuntimeException("contract interface {$name} is not closed");
    preg_match_all('/^ {2}([A-Za-z_$][A-Za-z0-9_$]*)\??:/m', substr($src, $start, $end - $start), $matches);
    return $matches[1];
}

/**
 * The projection plus its explicit exclusions must cover the contract
 * interface: no contract key is silently dropped and none is both compared and
 * excluded. Every projected key must be an explicit contract member (the index
 * signature is not an escape hatch for the canonical projection).
 */
function fixtureAssertProjectionCoversContract(string $name, array $projected, array $excluded): void
{
    $members = fixtureContractMembers($name);
    $memberSet = array_fill_keys($members, true);
    $projectedSet = array_fill_keys(array_keys($projected), true);
    foreach (array_keys($projected) as $key) {
        if (!isset($memberSet[$key])) throw new RuntimeException("$name: projected key '$key' is not a contract member");
    }
    $handled = $projectedSet;
    foreach ($excluded as $key) {
        if (!isset($memberSet[$key])) throw new RuntimeException("$name: excluded key '$key' is not a contract member (stale exclusion)");
        if (isset($projectedSet[$key])) throw new RuntimeException("$name: key '$key' is both projected and excluded");
        $handled[$key] = true;
    }
    foreach ($members as $member) {
        if (!isset($handled[$member])) throw new RuntimeException("$name: contract member '$member' is neither projected nor excluded");
    }
}

fixtureAssertProjectionCoversContract('FieldSchema', fixtureProjectField([]), $contractOnlyFieldKeys);
fixtureAssertProjectionCoversContract('FormPageConfig', fixtureProjectFormPage([]) ?? [], $contractOnlyFormPageKeys);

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

/* ---- page-level forms and customMessages use the same normalization ---- */

$paged = $loader->normalizeResource([
    'resource' => 'paged',
    'table' => 'paged',
    'label' => 'Paged',
    'create' => [
        'form' => ['tabs' => ['Content' => ['summary@update' => ['type' => 'dropdown', 'options' => ['draft' => 'Draft']]]]],
    ],
    'update' => ['customMessages' => ['flashSave' => 'Saved']],
]);
assert(isset($paged['create']['form']['tabs']['Content']['summary']));
assert(!isset($paged['create']['form']['tabs']['Content']['summary@update']));
assert($paged['create']['form']['tabs']['Content']['summary']['type'] === 'select');
assert($paged['create']['form']['tabs']['Content']['summary']['updateOnly'] === true);
assert($paged['update']['customMessages']['flashCreate'] === 'Saved');
assert($paged['update']['customMessages']['flashUpdate'] === 'Saved');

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
