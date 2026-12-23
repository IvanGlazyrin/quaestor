<?php

/*
 * Server-only rules (`unique`, `exists`) against the recording DB shim.
 *
 * The shim is the seam: Validation builds the query through
 * DB::table(...)->where(...)->exists(), and the shim records it while returning
 * a scripted answer. That asserts both the SQL-safety decisions (whitelisted
 * identifiers, bound values, exceptId clause) and the rule verdicts without a
 * real database.
 */

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/QueryBuilder.php';
require_once __DIR__ . '/../src/Validation.php';

use Illuminate\Support\Facades\DB;
use Quaestor\LaravelPhp\Validation;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

function resetDbShim(array $existsResults = []): void
{
    DB::$existsResults = $existsResults;
    DB::$queries = [];
    DB::$writes = [];
}

function rulesForm(string $rules, string $field = 'email'): array
{
    return ['fields' => [$field => ['rules' => $rules, 'label' => 'Email']]];
}

/* ---- unique: rejects a value that already exists ---- */

resetDbShim([true]);
$errors = Validation::validate(rulesForm('unique:users,email'), ['email' => 'taken@example.com']);
check(isset($errors['email']), 'unique must reject an existing value');
check(DB::$queries !== [], 'unique must query the database');
check(DB::$queries[0]['table'] === 'users', 'unique must query the named table');
check(
    DB::$queries[0]['wheres'] === [['email', '=', 'taken@example.com']],
    'unique must compare the named column with the bound value'
);

/* ---- unique: accepts a free value ---- */

resetDbShim([false]);
$errors = Validation::validate(rulesForm('unique:users,email'), ['email' => 'free@example.com']);
check(empty($errors['email']), 'unique must accept a free value');

/* ---- unique: explicit exceptId is added as id != param ---- */

resetDbShim([true]);
Validation::validate(rulesForm('unique:users,email,7'), ['email' => 'x']);
check(
    DB::$queries[0]['wheres'] === [['email', '=', 'x'], ['id', '!=', '7']],
    'unique must exclude the explicit except id'
);

/* ---- unique: on update the current record id is the default except id ---- */

resetDbShim([true]);
Validation::validate(rulesForm('unique:users,email'), ['email' => 'x'], 'update', '7');
check(
    DB::$queries[0]['wheres'] === [['email', '=', 'x'], ['id', '!=', '7']],
    'unique must exclude the current record on update'
);

resetDbShim([true]);
Validation::validate(rulesForm('unique:users,email'), ['email' => 'x'], 'create', '7');
check(count(DB::$queries[0]['wheres']) === 1, 'create must not exclude any id');

/* ---- unique: the column defaults to the field name ---- */

resetDbShim([true]);
Validation::validate(rulesForm('unique:users'), ['email' => 'x']);
check(DB::$queries[0]['wheres'][0][0] === 'email', 'unique without a column must use the field name');

/* ---- exists: rejects a value that is missing, accepts a present one ---- */

resetDbShim([false]);
$errors = Validation::validate(rulesForm('exists:users,id'), ['email' => 999]);
check(isset($errors['email']), 'exists must reject a missing value');

resetDbShim([true]);
$errors = Validation::validate(rulesForm('exists:users,id'), ['email' => 1]);
check(empty($errors['email']), 'exists must accept a present value');

/* ---- optional empty values skip the database ---- */

resetDbShim([true]);
$errors = Validation::validate(rulesForm('unique:users,email'), ['email' => '']);
check(empty($errors['email']) && DB::$queries === [], 'an empty optional value must not query the database');

/* ---- invalid identifiers never reach the database ---- */

foreach (['unique:users;DROP TABLE users,email', 'exists:users,id OR 1=1'] as $rules) {
    resetDbShim([true]);
    $threw = false;
    try {
        Validation::validate(rulesForm($rules), ['email' => 'x']);
    } catch (\InvalidArgumentException $e) {
        $threw = true;
    }
    check($threw, "invalid identifier must throw: $rules");
    check(DB::$queries === [], "invalid identifier must not reach the database: $rules");
}

/* ---- out-of-grammar parameters are rejected, not silently ignored ---- */

foreach (['unique:users,email,1,id', 'exists:users,id,deleted_at,0'] as $rules) {
    $threw = false;
    try {
        Validation::validate(rulesForm($rules), ['email' => 'x']);
    } catch (\InvalidArgumentException $e) {
        $threw = true;
    }
    check($threw, "unsupported parameters must throw: $rules");
}

/* ---- nested rows: unique uses the child row's own id as except ---- */

function nestedRulesForm(string $type, string $rules, ?string $itemKey = null): array
{
    $field = ['type' => $type, 'form' => ['email' => ['rules' => $rules, 'label' => 'Email']]];
    if ($itemKey !== null) {
        $field['props'] = ['itemKey' => $itemKey];
    }
    return ['fields' => ['items' => $field]];
}

resetDbShim([false]);
$errors = Validation::validate(nestedRulesForm('repeater', 'unique:users,email'), ['items' => [['id' => 1, 'email' => 'x']]], 'create');
check(empty($errors['items.0.email']), 'a nested row must not collide with itself');
check(
    DB::$queries[0]['wheres'] === [['email', '=', 'x'], ['id', '!=', 1]],
    'nested unique must exclude the child row id, got ' . var_export(DB::$queries[0]['wheres'], true)
);

resetDbShim([true]);
$errors = Validation::validate(nestedRulesForm('repeater', 'unique:users,email'), ['items' => [['id' => 2, 'email' => 'x']]], 'create');
check(isset($errors['items.0.email']), 'a nested row must reject another row\'s value');
check(DB::$queries[0]['wheres'][1] === ['id', '!=', 2], 'nested unique must exclude the row\'s own id');

resetDbShim([true]);
$errors = Validation::validate(nestedRulesForm('repeater', 'unique:users,email'), ['items' => [['email' => 'x']]], 'create');
check(isset($errors['items.0.email']), 'a nested row without an id excludes nothing');
check(count(DB::$queries[0]['wheres']) === 1, 'no id means no except clause');

resetDbShim([true]);
Validation::validate(nestedRulesForm('repeater', 'unique:users,email,7'), ['items' => [['id' => 2, 'email' => 'x']]], 'create');
check(
    DB::$queries[0]['wheres'][1] === ['id', '!=', '7'],
    'the explicit except id must win inside a nested row'
);

resetDbShim([false]);
Validation::validate(nestedRulesForm('repeater', 'unique:users,email', 'uuid'), ['items' => [['uuid' => '5', 'email' => 'x']]], 'create');
check(
    DB::$queries[0]['wheres'][1] === ['id', '!=', '5'],
    'a configured item key must be read, got ' . var_export(DB::$queries[0]['wheres'], true)
);

/* ---- nested rows: exists is checked too ---- */

resetDbShim([false]);
$errors = Validation::validate(nestedRulesForm('nestedform', 'exists:users,id'), ['items' => ['id' => 1, 'email' => 999]]);
check(isset($errors['items.email']), 'exists must reject a missing value inside a nested row');

resetDbShim([true]);
$errors = Validation::validate(nestedRulesForm('nestedform', 'exists:users,id'), ['items' => ['id' => 1, 'email' => 1]]);
check(empty($errors['items.email']), 'exists must accept a present value inside a nested row');

/* ---- nested form is one row: unique excludes its own id ---- */

resetDbShim([false]);
Validation::validate(nestedRulesForm('nestedform', 'unique:users,email'), ['items' => ['id' => 1, 'email' => 'x']], 'create');
check(
    DB::$queries[0]['wheres'] === [['email', '=', 'x'], ['id', '!=', 1]],
    'nested form unique must exclude its own id'
);

checkSummary();
echo "OK\n";
