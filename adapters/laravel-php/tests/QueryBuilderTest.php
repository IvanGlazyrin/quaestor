<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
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
            'tags' => ['type' => 'taglist'],
            'roles' => ['type' => 'checkboxlist'],
            'files' => ['type' => 'fileupload', 'mode' => 'multiple'],
            'one' => ['type' => 'fileupload'],
            'related' => ['type' => 'relation', 'multiple' => true],
            'single' => ['type' => 'relation'],
        ],
        'tabs' => [
            'main' => ['body' => ['type' => 'textarea']],
        ],
    ],
    'list' => [
        'columns' => [
            ['name' => 'listonly', 'type' => 'repeater'],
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

/* ---- HTTP list params: untrusted values, caps (SEC-6/SEC-8) ---- */

if (! method_exists(QueryBuilder::class, 'parseListQuery')) {
    fwrite(STDERR, "RED: QueryBuilder::parseListQuery() is missing - list params are not sanitized\n");
    exit(1);
}

$listRes = [
    'table' => 'todos',
    'list' => [
        'perPage' => 20,
        'defaultSort' => ['field' => 'id', 'dir' => 'desc'],
        'filters' => [['name' => 'status'], ['name' => 'title']],
    ],
];

// A query string can deliver arrays where a scalar is expected; they must
// never reach string contexts. perPage is capped at 500 and page stays >= 1.
$q = QueryBuilder::parseListQuery($listRes, [
    'page' => ['2'],
    'perPage' => ['10000'],
    'sort' => ['name'],
    'dir' => ['desc'],
    'search' => ['x'],
    'filters' => ['status' => ['open'], 'title' => ['a', 'b'], 'unknown' => 'x'],
]);
assert($q['page'] === 1, 'array page falls back to 1');
assert($q['perPage'] === 20, 'array perPage falls back to the schema default');
assert($q['sort'] === 'id', 'array sort falls back to the schema default');
assert($q['dir'] === 'desc', 'array dir falls back to the schema default');
assert($q['search'] === '', 'array search falls back to empty');
assert($q['filters'] === ['status' => 'open', 'title' => 'a'], 'filters keep declared names and the first scalar value');

$q = QueryBuilder::parseListQuery($listRes, ['page' => 3, 'perPage' => 10, 'sort' => 'title', 'dir' => 'asc', 'search' => 'foo']);
assert($q['page'] === 3);
assert($q['perPage'] === 10);
assert($q['sort'] === 'title');
assert($q['dir'] === 'asc');
assert($q['search'] === 'foo');

// perPage is capped at 500 (SEC-6).
$q = QueryBuilder::parseListQuery($listRes, ['page' => '2', 'perPage' => '10000']);
assert($q['page'] === 2);
assert($q['perPage'] === 500);

// Non-positive numbers keep the schema/HTTP defaults (mirrors Go ParseListQuery).
$q = QueryBuilder::parseListQuery($listRes, ['page' => 0, 'perPage' => -5]);
assert($q['page'] === 1);
assert($q['perPage'] === 20);

// select() caps again for direct callers and ignores array-valued params.
$built = QueryBuilder::select($listRes, [
    'perPage' => 10000,
    'page' => 2,
    'sort' => ['x'],
    'search' => ['x'],
    'filters' => ['status' => ['open']],
]);
$state = $built['rows']->state();
assert($state['limit'] === 500, 'select caps perPage at 500');
assert($state['offset'] === 500, 'offset uses the capped perPage');

/* ---- page is capped: a huge page must never overflow OFFSET ---- */

// (int) on an out-of-range numeric string wraps to a huge int; without a cap
// (page - 1) * perPage overflows to a float binding and the SQL driver errors.
foreach (['99999999999999999999', '1e30', '9223372036854775807', '-9223372036854775808'] as $page) {
    $built = QueryBuilder::select($listRes, ['page' => $page, 'perPage' => 500]);
    $offset = $built['rows']->state()['offset'];
    assert(is_int($offset), "the offset must be an int for page=$page, got " . get_debug_type($offset));
    assert($offset >= 0, "the offset is never negative for page=$page");
}

assert(defined(QueryBuilder::class . '::MAX_PAGE'), 'QueryBuilder::MAX_PAGE must exist');
$q = QueryBuilder::parseListQuery($listRes, ['page' => '99999999999999999999']);
assert($q['page'] === QueryBuilder::MAX_PAGE, 'a page beyond the cap is clamped, got ' . $q['page']);

$built = QueryBuilder::select($listRes, ['page' => '99999999999999999999', 'perPage' => 500]);
assert(
    $built['rows']->state()['offset'] === (QueryBuilder::MAX_PAGE - 1) * 500,
    'the offset is computed from the capped page'
);

/* ---- reads select schema columns only: no SELECT *, no undescribed columns ---- */

if (! method_exists(QueryBuilder::class, 'selectColumns')) {
    fwrite(STDERR, "RED: QueryBuilder::selectColumns() is missing - reads still select every table column\n");
    exit(1);
}

$users = [
    'table' => 'users',
    'form' => ['fields' => [
        'name' => ['type' => 'text'],
        'email' => ['type' => 'text'],
        'bio' => ['type' => 'textarea', 'readonly' => true],
        'avatar' => ['type' => 'fileupload'],
        'intro' => ['type' => 'section'],
        'footer' => ['type' => 'partial'],
        'posts.title' => ['type' => 'text'],
    ]],
    'list' => ['columns' => [
        ['name' => 'id'],
        ['name' => 'email'],
        ['name' => 'created_at'],
        ['name' => 'posts.label'],
    ]],
];

$columns = QueryBuilder::selectColumns($users);
assert($columns[0] === 'id', 'id is always selected first');
foreach (['name', 'email', 'bio', 'avatar', 'created_at'] as $expected) {
    assert(in_array($expected, $columns, true), "$expected is described by the schema and must be selected");
}
// password/remember_token/api_token exist in the table but not in the schema;
// section/partial are layout widgets and dotted keys are relations, not columns.
foreach (['password', 'remember_token', 'api_token', 'intro', 'footer', 'posts.title', 'posts.label'] as $excluded) {
    assert(! in_array($excluded, $columns, true), "$excluded must not be selected");
}
assert($columns === array_values(array_unique($columns)), 'columns are unique');

$built = QueryBuilder::select($users, []);
$state = $built['rows']->state();
assert($state['columns'] === $columns, 'the list query selects exactly the schema columns');
assert(! in_array('*', $state['columns'], true), 'reads never select *');

/* ---- non-data widgets, relation names and secrets are never selected ---- */

// Every entry here is a form/column entry that has no plain backing column
// (or must never be read back): selecting it would be an "Unknown column"
// SQL error or a leaked secret.
$widgets = [
    'table' => 'posts',
    'form' => [
        'fields' => [
            'title' => ['type' => 'text'],
            'slug' => ['type' => 'text'],
            // Layout / static content / action widgets.
            'intro' => ['type' => 'section'],
            'footer' => ['type' => 'partial'],
            'tip' => ['type' => 'hint'],
            'banner' => ['type' => 'html'],
            'note' => ['type' => 'markup'],
            'go' => ['type' => 'button'],
            // Attachments and media live in their own tables, not a column.
            'files' => ['type' => 'attach'],
            'cover' => ['type' => 'attachOne'],
            'gallery' => ['type' => 'attachMany'],
            'media' => ['type' => 'media'],
            // A relation field is named after the relation, not the
            // <name>_id column, and this adapter does not load relations.
            'author' => ['type' => 'relation'],
            // Secrets are never read back into the form.
            'password' => ['type' => 'password'],
            'token' => ['type' => 'hidden'],
            'csrf' => ['type' => 'text', 'hidden' => true],
            // A plain column with a secret-looking name is still a column:
            // the rule is the widget type, not the name.
            'legacy_secret' => ['type' => 'text'],
        ],
        // Fields that exist only inside tabs are flattened like the rest.
        'tabs' => ['main' => ['tab_only' => ['type' => 'text']]],
        'secondaryTabs' => ['side' => ['side_only' => ['type' => 'text']]],
    ],
    'list' => ['columns' => [
        ['name' => 'title'],
        ['name' => 'created_at', 'type' => 'datetime'],
        // A partial renders a template and a relation column named after
        // the relation is loaded through it - neither is a plain column.
        // html/custom only change rendering, so they stay columns.
        ['name' => 'status', 'type' => 'partial'],
        ['name' => 'summary', 'type' => 'custom'],
        ['name' => 'author', 'type' => 'relation'],
        ['name' => 'bio', 'type' => 'html'],
    ]],
];

$columns = QueryBuilder::selectColumns($widgets);
// html/custom list entries are render hints over a value, so they are columns.
foreach (['title', 'slug', 'legacy_secret', 'created_at', 'tab_only', 'side_only', 'summary', 'bio'] as $expected) {
    check(in_array($expected, $columns, true), "$expected is a real column and must be selected");
}
foreach ([
    'intro', 'footer', 'tip', 'banner', 'note', 'go', 'files', 'cover', 'gallery', 'media',
    'author', 'password', 'token', 'csrf', 'status',
] as $excluded) {
    check(! in_array($excluded, $columns, true), "$excluded must not be selected");
}

$built = QueryBuilder::select($widgets, []);
check($built['rows']->state()['columns'] === $columns, 'select() uses the same column whitelist');

/* ---- N2: a relation field named like its FK column is a real column ---- */

// `project_id: { type: relation }` is the foreign key column itself, not a
// relation name: edit must prefill it and the list cell must render it. A
// relation named after the relation (`author`) has no column in this adapter
// (it loads no relations), and neither does a multiple relation.
$fk = [
    'table' => 'todos',
    'form' => ['fields' => [
        'project_id' => ['type' => 'relation', 'relation' => 'project'],
        'author' => ['type' => 'relation'],
        'tags' => ['type' => 'relation', 'multiple' => true],
    ]],
    'list' => ['columns' => [
        ['name' => 'project_id', 'type' => 'relation'],
        ['name' => 'project', 'type' => 'relation'],
    ]],
];
$columns = QueryBuilder::selectColumns($fk);
check(in_array('project_id', $columns, true), 'a relation field named <name>_id is its FK column and must be selected');
check(! in_array('author', $columns, true), 'a relation named after the relation is not a column');
check(! in_array('tags', $columns, true), 'a multiple relation has no single column');
check(! in_array('project', $columns, true), 'a relation list column named after the relation is not a column');
check(QueryBuilder::isReadableField('project_id', ['type' => 'relation']) === true, 'the FK relation is readable');
check(QueryBuilder::isReadableField('author', ['type' => 'relation']) === false, 'the relation name is not readable');
check(in_array('project_id', QueryBuilder::select($fk, [])['rows']->state()['columns'], true), 'select() reads the FK column');

/* ---- N3: html/custom are render hints over a value, not non-columns ---- */

// partial renders a template and may have no backing column; html/custom only
// change how a value is displayed (docs-site/list.md "Column types"), so they
// are columns unless the schema says otherwise (column: false).
$hints = ['table' => 'posts', 'list' => ['columns' => [
    ['name' => 'body', 'type' => 'html'],
    ['name' => 'computed', 'type' => 'custom'],
    ['name' => 'preview', 'type' => 'partial'],
    ['name' => 'virtual', 'type' => 'html', 'column' => false],
]]];
$columns = QueryBuilder::selectColumns($hints);
check(in_array('body', $columns, true), 'an html list column is backed by a column');
check(in_array('computed', $columns, true), 'a custom list column is backed by a column');
check(! in_array('preview', $columns, true), 'a partial list column renders a template, not a column');
check(! in_array('virtual', $columns, true), 'column: false explicitly excludes a list column');

/* ---- N1: an empty submit of a never-read field must not clobber it ---- */

// The form UI builds a default for every field ("" for text-like widgets), so
// an untouched password/hidden/relation input is submitted empty. Writing it
// would erase the stored secret or FK that edit() deliberately never sends.
$secretRes = ['table' => 'users', 'form' => ['fields' => [
    'title' => ['type' => 'text'],
    'project_id' => ['type' => 'relation'],
    'author' => ['type' => 'relation'],
    'password' => ['type' => 'password'],
    'secret_token' => ['type' => 'hidden'],
    'bio' => ['type' => 'textarea'],
]]];

$hasWriteValues = method_exists(QueryBuilder::class, 'writeValues');
check($hasWriteValues, 'QueryBuilder::writeValues() exists - writes share the read whitelist');
if (! $hasWriteValues) {
    fwrite(STDERR, "RED: QueryBuilder::writeValues() is missing - empty never-read values reach UPDATE\n");
} else {
    $written = QueryBuilder::writeValues($secretRes, [
        'title' => 'A', 'project_id' => '', 'password' => '', 'secret_token' => '',
    ]);
    check($written === ['title' => 'A'], 'empty never-read values are not written, got ' . var_export($written, true));

    $written = QueryBuilder::writeValues($secretRes, ['password' => 'new-hash', 'project_id' => '5']);
    check(($written['password'] ?? null) === 'new-hash', 'a typed password is a deliberate write');
    check(($written['project_id'] ?? null) === '5', 'a picked relation id is a deliberate write');

    $written = QueryBuilder::writeValues($secretRes, ['project_id' => null]);
    check(array_key_exists('project_id', $written) && $written['project_id'] === null, 'null explicitly clears a relation');

    $written = QueryBuilder::writeValues($secretRes, ['author' => '7']);
    check(! array_key_exists('author', $written), 'a relation named after the relation is never written');

    $written = QueryBuilder::writeValues($secretRes, ['bio' => '']);
    check(array_key_exists('bio', $written) && $written['bio'] === '', 'a readable text column can be cleared');

    // The invariant: every writable field is either readable or protected
    // from its empty widget default.
    $fields = QueryBuilder::flattenFields($secretRes['form']);
    $readable = QueryBuilder::selectColumns($secretRes);
    foreach (array_keys(QueryBuilder::safeColumns($secretRes)) as $name) {
        check(
            in_array($name, $readable, true) || ! QueryBuilder::isWritableValue($name, $fields[$name] ?? null, ''),
            "$name is writable but never read: an empty submit must not write it"
        );
    }
}

// Executing the read projects the fixture row onto the selected columns:
// real values survive, a secret column outside the schema does not.
\Illuminate\Support\Facades\DB::$selectRows = [[(object) [
    'id' => 7,
    'title' => 'First',
    'slug' => 'first',
    'tab_only' => 'tab',
    'password' => 'secret-hash',
]]];
$rows = QueryBuilder::select($widgets, [])['rows']->get();
check($rows instanceof \Illuminate\Support\Collection, 'the query builder get() returns a Collection, like Laravel');
check($rows->count() === 1, 'the fixture row is returned');
$row = (array) $rows->first();
check(($row['id'] ?? null) === 7 && ($row['title'] ?? null) === 'First', 'selected columns keep their real values');
check(($row['tab_only'] ?? null) === 'tab', 'a tab-only field value is read');
check(! array_key_exists('password', $row), 'a non-selected table column is projected away');
check(is_array($rows->map(fn ($x) => (array) $x)->all()), 'a Collection maps to a plain array');

/* ---- a resource without a list section still reads id + form fields ---- */

$noList = ['table' => 'tags', 'form' => ['fields' => ['name' => ['type' => 'text']]]];
check(QueryBuilder::selectColumns($noList) === ['id', 'name'], 'a resource without list selects id + form fields');
$built = QueryBuilder::select($noList, []);
$state = $built['rows']->state();
check($state['columns'] === ['id', 'name'], 'select() works without a list section');
check($state['limit'] === 15 && $state['offset'] === 0, 'a missing list section keeps the default pagination');

/* ---- count on an empty table is 0, not an error ---- */

\Illuminate\Support\Facades\DB::$countResults = [];
$built = QueryBuilder::select($noList, []);
check($built['count']->count() === 0, 'count on an empty table is 0');

/* ---- search, filters, sort and pagination survive on the query builder ---- */

$queryRes = [
    'table' => 'todos',
    'form' => ['fields' => ['body' => ['type' => 'textarea']]],
    'list' => [
        'searchable' => ['title'],
        'columns' => [
            ['name' => 'title', 'sortable' => true],
            ['name' => 'status'],
            ['name' => 'body', 'searchable' => true],
        ],
        'filters' => [
            ['name' => 'status', 'type' => 'text'],
            ['name' => 'done', 'type' => 'checkbox'],
        ],
        'defaultSort' => ['field' => 'id', 'dir' => 'desc'],
    ],
];

$q = QueryBuilder::parseListQuery($queryRes, [
    'search' => 'foo',
    'sort' => 'title',
    'dir' => 'desc',
    'filters' => ['status' => 'open', 'done' => '1'],
    'page' => 3,
    'perPage' => 10,
]);
$built = QueryBuilder::select($queryRes, $q);
$rows = $built['rows']->state();
$count = $built['count']->state();

assert($rows['columns'] === ['id', 'title', 'status', 'body'], 'columns: id + list columns + form fields');

// Search is one grouped OR over whitelisted columns (list.searchable plus
// columns marked searchable); the term is a binding.
assert(isset($rows['wheres'][0]['nested']), 'search terms are wrapped in one group');
assert($rows['wheres'][0]['nested'] === [
    ['boolean' => 'and', 'column' => 'title', 'operator' => 'like', 'value' => '%foo%'],
    ['boolean' => 'or', 'column' => 'body', 'operator' => 'like', 'value' => '%foo%'],
], 'search binds the term against every whitelisted column');

// Filters are whitelisted and typed; values are bindings, never SQL text.
assert($rows['wheres'][1] === ['boolean' => 'and', 'column' => 'status', 'operator' => 'like', 'value' => '%open%'], 'text filter is a LIKE binding');
assert($rows['wheres'][2] === ['boolean' => 'and', 'column' => 'done', 'operator' => '=', 'value' => true], 'checkbox filter binds a boolean');

assert($rows['orders'] === [['title', 'desc']], 'the sortable sort is applied');
assert($rows['limit'] === 10 && $rows['offset'] === 20, 'pagination applies limit/offset');
assert($count['orders'] === [] && $count['limit'] === null && $count['offset'] === null, 'the count query has no order/limit/offset');
assert($count['wheres'] === $rows['wheres'], 'the count query keeps the same filters');

// A sort outside the whitelist never reaches the SQL: defaultSort is used.
$q = QueryBuilder::parseListQuery($queryRes, ['sort' => 'status" desc']);
$built = QueryBuilder::select($queryRes, $q);
assert($built['rows']->state()['orders'] === [['id', 'desc']], 'a non-whitelisted sort falls back to defaultSort');

// Direct callers: unknown filters are ignored, array values dropped.
$built = QueryBuilder::select($queryRes, ['filters' => ['password' => 'x', 'status' => 'open']]);
$wheres = $built['rows']->state()['wheres'];
assert(count($wheres) === 1 && $wheres[0]['column'] === 'status', 'unknown filter names are ignored');

// The table identifier is whitelisted even for direct callers.
$threw = false;
try {
    QueryBuilder::select(['table' => 'todos; DROP TABLE users'], []);
} catch (\InvalidArgumentException $e) {
    $threw = true;
}
assert($threw, 'an invalid table identifier is rejected');

/*
 * ---- identifier quoting: this asserts the shim's pseudo-SQL grammar ----
 * The adapter hands identifiers to Laravel's query builder, whose driver
 * grammar does the quoting. Without a live driver the test can only check the
 * shim's emulation (DB::$grammar + DBTable::toSql), not real MySQL/Postgres.
 */

$grammarRes = ['table' => 'todos', 'list' => ['columns' => [['name' => 'title', 'sortable' => true]]]];
$built = QueryBuilder::select($grammarRes, ['sort' => 'title', 'dir' => 'desc']);

\Illuminate\Support\Facades\DB::$grammar = 'mysql';
$mysql = $built['rows']->toSql();
assert(str_contains($mysql, '`todos`'), 'MySQL grammar quotes the table with backticks, got ' . $mysql);
assert(str_contains($mysql, '`title`'), 'MySQL grammar quotes the column with backticks, got ' . $mysql);
assert(! str_contains($mysql, '"'), 'no double-quoted identifier reaches MySQL, got ' . $mysql);

\Illuminate\Support\Facades\DB::$grammar = 'pgsql';
$pgsql = $built['rows']->toSql();
assert(str_contains($pgsql, '"todos"') && str_contains($pgsql, '"title"'), 'Postgres grammar quotes with double quotes, got ' . $pgsql);

/* ---- repeater/nested-form values: JSON text on write, decoded on read ---- */

// A repeater arrives from the request as an array; binding it as-is makes the
// SQL driver fail, so it must be json_encode'd before insert/update.
if (! method_exists(QueryBuilder::class, 'encodeValues')) {
    fwrite(STDERR, "RED: QueryBuilder::encodeValues() is missing - repeater arrays reach the SQL bindings as-is\n");
    exit(1);
}
$encoded = QueryBuilder::encodeValues([
    'title' => 'T',
    'blocks' => [['type' => 'hero', 'text' => 'Hi']],
    'meta' => ['seo' => 'x'],
    'count' => 3,
    'active' => true,
    'note' => null,
]);
assert($encoded['blocks'] === '[{"type":"hero","text":"Hi"}]', 'repeater rows are JSON-encoded, got ' . var_export($encoded['blocks'], true));
assert($encoded['meta'] === '{"seo":"x"}', 'nested-form objects are JSON-encoded');
assert($encoded['title'] === 'T' && $encoded['count'] === 3 && $encoded['active'] === true && $encoded['note'] === null, 'scalars are bound untouched');

// The read path must hand the repeater widget an array again.
if (! method_exists(QueryBuilder::class, 'decodeRecord')) {
    fwrite(STDERR, "RED: QueryBuilder::decodeRecord() is missing - the repeater widget receives a JSON string\n");
    exit(1);
}
$decoded = QueryBuilder::decodeRecord($res, [
    'meta' => '[{"value":1}]',
    'title' => '[1,2]',
    'listonly' => '[{"a":1}]',
    'tags' => '["a","b"]',
    'roles' => '["admin"]',
    'files' => '["/x.pdf","/y.pdf"]',
    'one' => '"/z.pdf"',
    'related' => '["1","2"]',
    'single' => '1',
]);
assert(is_array($decoded['meta']) && $decoded['meta'][0]['value'] === 1, 'a repeater column is decoded back to an array');
// The title value is valid JSON on purpose: without the column-type filter it
// would decode and this assertion would fail.
assert($decoded['title'] === '[1,2]', 'only structured columns are decoded');
assert(is_array($decoded['listonly']), 'a repeater declared only as a list column is decoded');
assert($decoded['tags'] === ['a', 'b'], 'taglist arrays are decoded');
assert($decoded['roles'] === ['admin'], 'checkboxlist arrays are decoded');
assert($decoded['files'] === ['/x.pdf', '/y.pdf'], 'multiple fileupload arrays are decoded');
assert($decoded['one'] === '"/z.pdf"', 'a single fileupload stays a scalar');
// A relation is not a JSON column: a single one is a scalar id, a multiple one
// has no single column (it is neither read nor written).
assert($decoded['related'] === '["1","2"]', 'a multiple relation is not decoded as a JSON column');
assert($decoded['single'] === '1', 'a single relation id stays a scalar');
$roundTrip = QueryBuilder::decodeRecord($res, QueryBuilder::encodeValues(['tags' => ['a', 'b']]));
assert($roundTrip['tags'] === ['a', 'b'], 'a taglist round-trips through encode/decode');
assert(QueryBuilder::decodeRecord($res, ['meta' => '{broken'])['meta'] === '{broken', 'invalid JSON stays as stored');

// check() collects failures instead of stopping; without this call they were
// silently swallowed and the test printed OK anyway.
checkSummary();

echo "OK\n";
