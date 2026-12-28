<?php

if (file_exists(__DIR__ . '/../vendor/autoload.php')) {
    require_once __DIR__ . '/../vendor/autoload.php';
}
require_once __DIR__ . '/FrameworkShim.php';
require_once __DIR__ . '/../src/Contract.php';
require_once __DIR__ . '/../src/PermissionMiddleware.php';
require_once __DIR__ . '/../src/SchemaLoader.php';
require_once __DIR__ . '/../src/QueryBuilder.php';
require_once __DIR__ . '/../src/Validation.php';
require_once __DIR__ . '/../src/RelationContext.php';
require_once __DIR__ . '/../src/RelationRepository.php';
require_once __DIR__ . '/../src/AdminController.php';
require_once __DIR__ . '/../src/QuaestorServiceProvider.php';

use Quaestor\LaravelPhp\AdminController;
use Quaestor\LaravelPhp\QuaestorServiceProvider;
use Quaestor\LaravelPhp\SchemaLoader;

if ((int) ini_get('zend.assertions') !== 1) {
    fwrite(STDERR, "zend.assertions must be enabled to run this test (php -d zend.assertions=1)\n");
    exit(1);
}
ini_set('assert.exception', '1');

$rc = new ReflectionClass(AdminController::class);

/* ---- base_url is configurable; nothing may hardcode '/admin' ---- */

if (! $rc->hasMethod('baseUrl')) {
    fwrite(STDERR, "RED: AdminController::baseUrl() is missing - the admin prefix is hardcoded\n");
    exit(1);
}
$controller = $rc->newInstanceWithoutConstructor();
$baseUrl = $rc->getMethod('baseUrl');
$baseUrl->setAccessible(true);

/*
 * One normalization for routes and props: '' and '/' are the same root path,
 * a missing/invalid value is the /admin default, and no trailing slash ever
 * survives (a '/' prefix used to produce '//todos' props).
 */
foreach ([
    ['/panel', '/panel'],
    ['panel/', '/panel'],
    ['/panel//', '/panel'],
    ['panel', '/panel'],
    ['/', ''],
    ['///', ''],
    ['', '/admin'],
    [null, '/admin'],
    [['panel'], '/admin'],
    [42, '/admin'],
] as [$configured, $expected]) {
    $shown = is_scalar($configured) ? var_export($configured, true) : get_debug_type($configured);
    $GLOBALS['quaestor_test_config'] = ['quaestor.base_url' => $configured];
    check($baseUrl->invoke($controller) === $expected, "AdminController::baseUrl() with $shown must be '$expected'");
    if (method_exists(QuaestorServiceProvider::class, 'normalizeBaseUrl')) {
        check(QuaestorServiceProvider::normalizeBaseUrl($configured) === $expected, "normalizeBaseUrl($shown) must be '$expected'");
    }
}
check(method_exists(QuaestorServiceProvider::class, 'normalizeBaseUrl'), 'the provider exposes the shared base_url normalization');

/* ---- upload disks: config allowlist, previous behavior by default ---- */

if (! method_exists(AdminController::class, 'uploadDisk')) {
    fwrite(STDERR, "RED: AdminController::uploadDisk() is missing - upload disks are not allowlisted\n");
    exit(1);
}
check(AdminController::uploadDisk('public', ['public'], []) === 'public', 'a listed disk is allowed');
check(AdminController::uploadDisk('s3', ['public'], ['public', 's3']) === null, 'a disk outside the allowlist is rejected');
check(AdminController::uploadDisk('s3', null, ['public', 's3']) === 's3', 'unset allowlist keeps every filesystem disk');
check(AdminController::uploadDisk('public', null, []) === 'public', 'no disk configuration at all stays permissive');

// null means "no restriction"; an empty list is a restriction that allows
// nothing (the config comment says a list restricts).
check(AdminController::uploadDisk('s3', [], ['public', 's3']) === null, 'an empty allowlist forbids every disk, even configured ones');
check(AdminController::uploadDisk('public', [], []) === null, 'an empty allowlist forbids uploads entirely');

// A non-string `disk` request input is rejected, not silently replaced by
// the default disk.
check(AdminController::uploadDisk(['s3'], null, ['s3']) === null, 'an array disk is rejected');
check(AdminController::uploadDisk(42, ['public'], []) === null, 'a numeric disk is rejected');

/* ---- upload(): non-string disk aborts 422 before touching the file ---- */

$upload = new class extends \Illuminate\Http\Request {
    public function validate($rules)
    {
        return [];
    }

    public function input($key = null, $default = null)
    {
        return $key === 'disk' ? ['s3'] : $default;
    }

    public function file($key = null, $default = null)
    {
        throw new \LogicException('file() must not be reached for an invalid disk');
    }
};
$status = 'no abort';
try {
    $controller->upload($upload);
} catch (\Illuminate\Http\Exceptions\HttpException $e) {
    $status = $e->getStatusCode();
} catch (\Throwable $e) {
    $status = 'error: ' . $e->getMessage();
}
check($status === 422, 'a non-string disk must abort 422, got ' . $status);

/* ---- navigation filters through the real gate callback ---- */

$loader = new class extends SchemaLoader {
    public function __construct()
    {
    }

    public function get(string $name): ?array
    {
        return $name === 'todos' ? [
            'resource' => 'todos',
            'table' => 'todos',
            'label' => 'Todos',
            'list' => ['columns' => []],
            'permissions' => [],
        ] : null;
    }

    public function navigation(string $baseUrl = '/admin', ?callable $can = null): array
    {
        $GLOBALS['quaestor_nav'] = ['base' => $baseUrl, 'can' => $can];
        return [];
    }
};
$withLoader = new AdminController($loader);
$navigation = $rc->getMethod('navigation');
$navigation->setAccessible(true);

$GLOBALS['quaestor_test_config'] = ['quaestor.base_url' => '/panel'];
$navigation->invoke($withLoader, new class extends \Illuminate\Http\Request {});

$recorded = $GLOBALS['quaestor_nav'] ?? null;
check($recorded !== null && $recorded['base'] === '/panel', 'navigation must use the configured base URL');
check(is_callable($recorded['can']), 'navigation must receive a gate callback');
check($recorded['can']('todos.view') === false, 'without a Gate nothing is granted');
\Illuminate\Support\Facades\Gate::$abilities = ['todos.view'];
check($recorded['can']('todos.view') === true, 'a granted permission must stay visible');
\Illuminate\Support\Facades\Gate::$abilities = [];

/* ---- index(): one count query through the query builder ---- */

$listRequest = new class extends \Illuminate\Http\Request {
    public function query($key = null, $default = null)
    {
        return [];
    }
};

\Illuminate\Support\Facades\DB::$tableQueries = [];
\Illuminate\Support\Facades\DB::$countResults = [3];
$props = $withLoader->index($listRequest, 'todos');
$countQueries = array_values(array_filter(\Illuminate\Support\Facades\DB::$tableQueries, fn ($query) => ($query['aggregate'] ?? null) === 'count'));
check(count($countQueries) === 1, 'the count query must run exactly once, ran ' . count($countQueries));
check($props['records']['total'] === 3, 'the total comes from the count query');
check($countQueries[0]['table'] === 'todos', 'the count query targets the resource table');
$pageQueries = array_values(array_filter(\Illuminate\Support\Facades\DB::$tableQueries, fn ($query) => ($query['aggregate'] ?? null) === null));
check(count($pageQueries) === 1, 'the page query must run exactly once, ran ' . count($pageQueries));
check($pageQueries[0]['limit'] === 15 && $pageQueries[0]['offset'] === 0, 'the page query applies the default pagination');
// get() returns a Collection in Laravel; the controller must map it to a
// plain list of arrays, never hand the Collection to array_map().
check(is_array($props['records']['data']) && array_is_list($props['records']['data']), 'records.data is a plain list of arrays');

/* ---- index() on an empty table: total 0 and a sane paginator envelope ---- */

\Illuminate\Support\Facades\DB::$tableQueries = [];
\Illuminate\Support\Facades\DB::$selectRows = [];
\Illuminate\Support\Facades\DB::$countResults = [0];
$props = $withLoader->index($listRequest, 'todos');
check($props['records']['total'] === 0, 'an empty table has total 0');
check($props['records']['data'] === [], 'an empty table returns no rows');
check($props['records']['from'] === 0 && $props['records']['to'] === 0, 'an empty page has from/to 0');
check($props['records']['lastPage'] === 1, 'an empty table still has one page');

/* ---- repeater columns: encoded on store/update, decoded on read ---- */

$pagesLoader = new class extends SchemaLoader {
    public function __construct()
    {
    }

    public function get(string $name): ?array
    {
        return $name === 'pages' ? [
            'resource' => 'pages',
            'table' => 'pages',
            'label' => 'Pages',
            'form' => ['fields' => [
                'title' => ['type' => 'text'],
                'blocks' => ['type' => 'repeater'],
                // The FK column of a relation: read (edit prefills it) but an
                // empty widget value must not erase it.
                'project_id' => ['type' => 'relation'],
                // Described by the schema but never read back: a password
                // input and a hidden token.
                'password' => ['type' => 'password'],
                'secret_token' => ['type' => 'hidden'],
            ]],
            'list' => ['columns' => [
                ['name' => 'id'],
                ['name' => 'title'],
                ['name' => 'blocks', 'type' => 'repeater'],
                // List-only repeater: decoded without a matching form field.
                ['name' => 'notes', 'type' => 'repeater'],
            ]],
            'permissions' => [],
        ] : null;
    }

    public function navigation(string $baseUrl = '/admin', ?callable $can = null): array
    {
        return [];
    }
};
$pages = new AdminController($pagesLoader);
$GLOBALS['quaestor_test_config'] = ['quaestor.base_url' => '/admin'];
$blocksJson = '[{"type":"hero","text":"Hi"}]';

$writeRequest = new class extends \Illuminate\Http\Request {
    public function all($keys = null)
    {
        return [
            'title' => 'Landing',
            'blocks' => [['type' => 'hero', 'text' => 'Hi']],
        ];
    }
};

\Illuminate\Support\Facades\DB::$writes = [];
$pages->store($writeRequest, 'pages');
check(count(\Illuminate\Support\Facades\DB::$writes) === 1, 'store must run one insert');
$insert = \Illuminate\Support\Facades\DB::$writes[0]['values'] ?? [];
check(($insert['blocks'] ?? null) === $blocksJson, 'store must JSON-encode the repeater, got ' . var_export($insert['blocks'] ?? null, true));
check(($insert['title'] ?? null) === 'Landing', 'store keeps scalar values');

\Illuminate\Support\Facades\DB::$writes = [];
$pages->update($writeRequest, 'pages', '3');
check(count(\Illuminate\Support\Facades\DB::$writes) === 1 && \Illuminate\Support\Facades\DB::$writes[0]['op'] === 'update', 'update must run one update');
$update = \Illuminate\Support\Facades\DB::$writes[0]['values'] ?? [];
check(($update['blocks'] ?? null) === $blocksJson, 'update must JSON-encode the repeater, got ' . var_export($update['blocks'] ?? null, true));

// The form UI defaults every field, so an untouched never-read input arrives
// as "": update must not erase the stored FK, password or hidden token.
$clobberRequest = new class extends \Illuminate\Http\Request {
    public function all($keys = null)
    {
        return ['title' => 'A', 'project_id' => '', 'password' => '', 'secret_token' => ''];
    }
};
\Illuminate\Support\Facades\DB::$writes = [];
$pages->update($clobberRequest, 'pages', '3');
check(count(\Illuminate\Support\Facades\DB::$writes) === 1, 'update runs one write for the edited title');
$update = \Illuminate\Support\Facades\DB::$writes[0]['values'] ?? [];
check(($update['title'] ?? null) === 'A', 'update keeps the edited value');
check(! array_key_exists('project_id', $update), 'update must not erase the FK with an empty relation value');
check(! array_key_exists('password', $update), 'update must not erase the password with an empty value');
check(! array_key_exists('secret_token', $update), 'update must not erase the hidden token with an empty value');

// store(): the same protection - an empty password is not inserted.
$storeRequest = new class extends \Illuminate\Http\Request {
    public function all($keys = null)
    {
        return ['title' => 'B', 'password' => ''];
    }
};
\Illuminate\Support\Facades\DB::$writes = [];
$pages->store($storeRequest, 'pages');
$insert = \Illuminate\Support\Facades\DB::$writes[0]['values'] ?? [];
check(! array_key_exists('password', $insert), 'store must not insert an empty never-read value');

// edit(): the form record carries the decoded array, not the JSON text -
// and only columns the schema describes: a table column outside the schema
// (password, remember_token, ...) never reaches the Inertia props.
\Illuminate\Support\Facades\DB::$tableQueries = [];
\Illuminate\Support\Facades\DB::$selectOneRows = [(object) [
    'id' => 3,
    'title' => 'Landing',
    'blocks' => $blocksJson,
    'notes' => '[]',
    'password' => 'secret-hash',
    'secret_token' => 'hidden-token',
    'remember_token' => 'secret-token',
]];
$props = $pages->edit($listRequest, 'pages', '3');
check(is_array($props['record']['blocks'] ?? null), 'edit must decode the repeater record, got ' . get_debug_type($props['record']['blocks'] ?? null));
check(($props['record']['blocks'][0]['type'] ?? null) === 'hero', 'edit keeps the row values');
check(! array_key_exists('password', $props['record']), 'edit props must not carry an undescribed column');
check(! array_key_exists('secret_token', $props['record']), 'edit props must not carry a hidden token field');
check(! array_key_exists('remember_token', $props['record']), 'edit props must not carry a token column');
$editQuery = \Illuminate\Support\Facades\DB::$tableQueries[0] ?? [];
$schemaColumns = \Quaestor\LaravelPhp\QueryBuilder::selectColumns($pagesLoader->get('pages'));
check($editQuery['table'] === 'pages', 'edit targets the resource table');
check($editQuery['columns'] === $schemaColumns, 'edit selects exactly the schema columns');
check(! in_array('password', $editQuery['columns'], true), 'the edit query never selects a password field, even a described one');
check(! in_array('secret_token', $editQuery['columns'], true), 'the edit query never selects a hidden field');
check($editQuery['wheres'] === [['boolean' => 'and', 'column' => 'id', 'operator' => '=', 'value' => '3']], 'edit binds the id');
check($editQuery['limit'] === 1, 'edit reads one row');

// index(): list rows are decoded for repeater columns too, including a
// repeater declared only as a list column; secret columns stay out of props.
\Illuminate\Support\Facades\DB::$tableQueries = [];
\Illuminate\Support\Facades\DB::$selectRows = [[(object) [
    'id' => 3,
    'title' => 'Landing',
    'blocks' => $blocksJson,
    'notes' => '[{"a":1}]',
    'password' => 'secret-hash',
]]];
\Illuminate\Support\Facades\DB::$countResults = [1];
$props = $pages->index($listRequest, 'pages');
check(is_array($props['records']['data'][0]['blocks'] ?? null), 'index must decode repeater list values, got ' . get_debug_type($props['records']['data'][0]['blocks'] ?? null));
check(is_array($props['records']['data'][0]['notes'] ?? null), 'index must decode list-only repeater values, got ' . get_debug_type($props['records']['data'][0]['notes'] ?? null));
check(! array_key_exists('password', $props['records']['data'][0]), 'index props must not carry an undescribed column');
$listQuery = \Illuminate\Support\Facades\DB::$tableQueries[0] ?? [];
check($listQuery['columns'] === $schemaColumns, 'index selects exactly the schema columns');
check(! in_array('*', $listQuery['columns'], true), 'index never selects *');
check($listQuery['limit'] === 15 && $listQuery['offset'] === 0, 'index applies pagination');

checkSummary();

echo "OK\n";
