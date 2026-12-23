<?php

/*
 * Minimal framework stand-ins so package classes can be loaded without a
 * Laravel application (this repository has no vendor/ directory). When the
 * real illuminate/support package is installed the shim defines nothing.
 */

namespace Illuminate\Http {
    if (! class_exists(Request::class)) {
        class Request
        {
            public function route($param = null, $default = null)
            {
                return $default;
            }

            public function query($key = null, $default = null)
            {
                return $default;
            }
        }
    }
}

namespace Illuminate\Http\Exceptions {
    if (! class_exists(HttpException::class)) {
        class HttpException extends \RuntimeException
        {
            public function __construct(private int $statusCode, string $message = '')
            {
                parent::__construct($message !== '' ? $message : 'HTTP ' . $statusCode);
            }

            public function getStatusCode(): int
            {
                return $this->statusCode;
            }
        }
    }
}

namespace Illuminate\Support\Facades {
    if (! class_exists(Facade::class)) {
        class Facade
        {
            /** Test container read by PermissionMiddleware::gateConfigured(). */
            public static $app;

            public static function getFacadeApplication()
            {
                return static::$app;
            }
        }
    }

    if (! class_exists(Gate::class)) {
        class Gate
        {
            /** Abilities this test Gate allows; empty means deny everything. */
            public static array $abilities = [];

            public static function allows($ability): bool
            {
                return in_array($ability, static::$abilities, true);
            }
        }
    }

    if (! class_exists(DB::class)) {
        /** Recording DB facade: reads pop queued rows, writes are recorded. */
        class DB
        {
            public static int $selectOneCalls = 0;

            /** @var list<mixed> Rows returned by successive selectOne() calls. */
            public static array $selectOneRows = [];

            /** @var list<mixed> Rows returned by successive select() calls. */
            public static array $selectRows = [];

            /** @var list<array{table:string,op:string,values:array}> Recorded writes. */
            public static array $writes = [];

            /** @var list<bool> Results returned by successive exists() calls. */
            public static array $existsResults = [];

            /** @var list<array{table:string,wheres:list<array{0:string,1:string,2:mixed}>}> Recorded exists() queries. */
            public static array $queries = [];

            /** @var list<array> States of query builders executed through get()/first()/count(). */
            public static array $tableQueries = [];

            /** @var list<int> Results returned by successive count() calls. */
            public static array $countResults = [];

            /** Driver grammar emulated by DBTable::toSql(): 'mysql' or 'pgsql'. */
            public static string $grammar = 'pgsql';

            public static function select(string $sql, array $bindings = []): array
            {
                return array_shift(self::$selectRows) ?? [];
            }

            public static function selectOne(string $sql, array $bindings = [])
            {
                self::$selectOneCalls++;
                return array_shift(self::$selectOneRows);
            }

            public static function table(string $table): DBTable
            {
                return new DBTable($table);
            }
        }

        /**
         * Minimal query builder: records the call chain, projects scripted rows
         * onto the selected columns (a test row carrying a secret column must
         * not leak it past select()) and renders pseudo SQL with driver-style
         * identifier quoting for grammar assertions.
         */
        class DBTable
        {
            /** @var list<string> */
            private array $columns = [];

            /** @var list<array> */
            private array $wheres = [];

            /** @var list<array{0:string,1:string}> */
            private array $orders = [];

            private ?int $limit = null;

            private ?int $offset = null;

            public function __construct(public string $table)
            {
            }

            public function select($columns = ['*']): static
            {
                $this->columns = array_values((array) $columns);
                return $this;
            }

            public function where($column, $operator = null, $value = null, $boolean = 'and'): static
            {
                if ($column instanceof \Closure) {
                    $nested = new self($this->table);
                    $column($nested);
                    $this->wheres[] = ['boolean' => $boolean, 'nested' => $nested->wheres];
                    return $this;
                }
                if (func_num_args() === 2) {
                    $value = $operator;
                    $operator = '=';
                }
                $this->wheres[] = ['boolean' => $boolean, 'column' => (string) $column, 'operator' => (string) $operator, 'value' => $value];
                return $this;
            }

            public function orWhere($column, $operator = null, $value = null): static
            {
                if (func_num_args() === 2) {
                    $value = $operator;
                    $operator = '=';
                }
                return $this->where($column, $operator, $value, 'or');
            }

            public function whereIn($column, array $values): static
            {
                return $this;
            }

            public function orderBy($column, $direction = 'asc'): static
            {
                $this->orders[] = [(string) $column, strtolower((string) $direction) === 'desc' ? 'desc' : 'asc'];
                return $this;
            }

            public function offset($value): static
            {
                $this->offset = (int) $value;
                return $this;
            }

            public function limit($value): static
            {
                $this->limit = (int) $value;
                return $this;
            }

            public function get(): \Illuminate\Support\Collection
            {
                $this->record();
                // Laravel's Builder::get() returns a Collection, never an
                // array; the shim must do the same or array_map() looks fine
                // here and fails on a real app.
                return new \Illuminate\Support\Collection(
                    array_map(fn ($row) => $this->project($row), array_shift(DB::$selectRows) ?? [])
                );
            }

            public function first()
            {
                $saved = $this->limit;
                $this->limit = 1; // first() adds limit 1, like Laravel
                $this->record();
                $this->limit = $saved;
                $row = array_shift(DB::$selectOneRows);
                return $row === null ? null : $this->project($row);
            }

            public function count(): int
            {
                $state = $this->state();
                $state['aggregate'] = 'count';
                DB::$tableQueries[] = $state;
                return (int) (array_shift(DB::$countResults) ?? 0);
            }

            public function exists(): bool
            {
                DB::$queries[] = ['table' => $this->table, 'wheres' => $this->basicWheres($this->wheres)];
                return array_shift(DB::$existsResults) ?? false;
            }

            public function insert(array $values): bool
            {
                DB::$writes[] = ['table' => $this->table, 'op' => 'insert', 'values' => $values];
                return true;
            }

            public function update(array $values): int
            {
                DB::$writes[] = ['table' => $this->table, 'op' => 'update', 'values' => $values];
                return 1;
            }

            public function delete(): int
            {
                DB::$writes[] = ['table' => $this->table, 'op' => 'delete', 'values' => []];
                return 1;
            }

            /** The recorded call chain, for assertions. */
            public function state(): array
            {
                return [
                    'table' => $this->table,
                    'columns' => $this->columns,
                    'wheres' => $this->wheres,
                    'orders' => $this->orders,
                    'limit' => $this->limit,
                    'offset' => $this->offset,
                    'aggregate' => null,
                ];
            }

            /** Pseudo SQL with driver-style identifier quoting (MySQL vs Postgres). */
            public function toSql(): string
            {
                $quote = DB::$grammar === 'mysql'
                    ? fn (string $id): string => '`' . str_replace('`', '``', $id) . '`'
                    : fn (string $id): string => '"' . str_replace('"', '""', $id) . '"';
                $columns = $this->columns === [] ? ['*'] : $this->columns;
                $sql = 'select ' . implode(', ', array_map(fn ($c) => $c === '*' ? '*' : $quote($c), $columns)) . ' from ' . $quote($this->table);
                if ($this->wheres !== []) {
                    $sql .= ' where ' . $this->renderWheres($this->wheres, $quote);
                }
                if ($this->orders !== []) {
                    $sql .= ' order by ' . implode(', ', array_map(fn ($o) => $quote($o[0]) . ' ' . $o[1], $this->orders));
                }
                if ($this->limit !== null) {
                    $sql .= ' limit ' . $this->limit;
                }
                if ($this->offset !== null) {
                    $sql .= ' offset ' . $this->offset;
                }
                return $sql;
            }

            private function record(): void
            {
                DB::$tableQueries[] = $this->state();
            }

            private function project($row)
            {
                if ($this->columns === [] || $this->columns === ['*']) {
                    return $row;
                }
                $data = (array) $row;
                $out = [];
                foreach ($this->columns as $column) {
                    if (array_key_exists($column, $data)) {
                        $out[$column] = $data[$column];
                    }
                }
                return (object) $out;
            }

            private function renderWheres(array $wheres, callable $quote): string
            {
                $sql = '';
                foreach ($wheres as $where) {
                    $part = isset($where['nested'])
                        ? '(' . $this->renderWheres($where['nested'], $quote) . ')'
                        : $quote($where['column']) . ' ' . $where['operator'] . ' ?';
                    $sql .= $sql === '' ? $part : ($where['boolean'] === 'or' ? ' or ' : ' and ') . $part;
                }
                return $sql;
            }

            /** @return list<array{0:string,1:string,2:mixed}> */
            private function basicWheres(array $wheres): array
            {
                $out = [];
                foreach ($wheres as $where) {
                    if (isset($where['nested'])) {
                        $out = array_merge($out, $this->basicWheres($where['nested']));
                        continue;
                    }
                    $out[] = [$where['column'], $where['operator'], $where['value']];
                }
                return $out;
            }
        }
    }

    if (! class_exists(Route::class)) {
        /**
         * Recording Route facade. Registrations keep their uri unprefixed and
         * record the group prefix and where() constraints separately, so tests
         * can assert them (the real Laravel joins them into the route).
         */
        class Route
        {
            /** @var list<RouteRegistration> */
            public static array $registered = [];

            /** @var list<mixed> */
            private static array $groupMiddleware = [];

            private static mixed $groupPrefix = null;

            public static function middleware($middleware): RouteGroup
            {
                return new RouteGroup((array) $middleware);
            }

            public static function __callStatic($method, $args)
            {
                return self::register((string) $method, (string) $args[0], self::$groupMiddleware, $args[1] ?? null);
            }

            public static function register(string $method, string $uri, array $middleware, mixed $handler = null): RouteRegistration
            {
                return new RouteRegistration($method, $uri, $middleware, self::$groupPrefix, $handler);
            }

            public static function group(array $middleware, callable $routes, mixed $prefix = null): void
            {
                $previousMiddleware = self::$groupMiddleware;
                $previousPrefix = self::$groupPrefix;
                self::$groupMiddleware = $middleware;
                self::$groupPrefix = $prefix;
                try {
                    $routes();
                } finally {
                    self::$groupMiddleware = $previousMiddleware;
                    self::$groupPrefix = $previousPrefix;
                }
            }
        }

        class RouteGroup
        {
            private mixed $prefix = null;

            public function __construct(private array $middleware)
            {
            }

            public function prefix(mixed $prefix): self
            {
                $this->prefix = $prefix;
                return $this;
            }

            public function group(callable $routes): void
            {
                Route::group($this->middleware, $routes, $this->prefix);
            }

            public function __call($method, $args)
            {
                return Route::register($method, (string) ($args[0] ?? ''), $this->middleware, $args[1] ?? null);
            }
        }

        class RouteRegistration
        {
            /** @var list<mixed> */
            public array $middleware;

            /** @var array<string,string> where() constraints by parameter name. */
            public array $wheres = [];

            public function __construct(
                public string $method,
                public string $uri,
                array $groupMiddleware,
                public mixed $prefix = null,
                public mixed $handler = null,
            ) {
                $this->middleware = $groupMiddleware;
                Route::$registered[] = $this;
            }

            public function middleware($middleware): self
            {
                $this->middleware = array_merge($this->middleware, (array) $middleware);
                return $this;
            }

            public function where(string $name, string $expression): self
            {
                $this->wheres[$name] = $expression;
                return $this;
            }
        }
    }
}

namespace Illuminate\Support {
    if (! class_exists(Collection::class)) {
        /**
         * Minimal stand-in for Illuminate\Support\Collection - the type the
         * real query builder's get() returns. Only the surface the adapter
         * and tests use is implemented; map()/all()/iteration must behave
         * like the real thing, so array-only code fails here as it would in
         * Laravel.
         *
         * @implements \ArrayAccess<int|string,mixed>
         * @implements \IteratorAggregate<int|string,mixed>
         */
        class Collection implements \ArrayAccess, \IteratorAggregate, \Countable
        {
            /** @param array<int|string,mixed> $items */
            public function __construct(private array $items = [])
            {
            }

            /** @return array<int|string,mixed> */
            public function all(): array
            {
                return $this->items;
            }

            /** @return array<int|string,mixed> */
            public function toArray(): array
            {
                return $this->items;
            }

            public function map(callable $callback): self
            {
                $out = [];
                foreach ($this->items as $key => $item) {
                    $out[$key] = $callback($item, $key);
                }
                return new self($out);
            }

            public function each(callable $callback): self
            {
                foreach ($this->items as $key => $item) {
                    if ($callback($item, $key) === false) {
                        break;
                    }
                }
                return $this;
            }

            public function first(): mixed
            {
                return $this->items[array_key_first($this->items)] ?? null;
            }

            public function count(): int
            {
                return count($this->items);
            }

            public function isEmpty(): bool
            {
                return $this->items === [];
            }

            public function getIterator(): \Traversable
            {
                return new \ArrayIterator($this->items);
            }

            public function offsetExists(mixed $offset): bool
            {
                return isset($this->items[$offset]);
            }

            public function offsetGet(mixed $offset): mixed
            {
                return $this->items[$offset] ?? null;
            }

            public function offsetSet(mixed $offset, mixed $value): void
            {
                if ($offset === null) {
                    $this->items[] = $value;
                } else {
                    $this->items[$offset] = $value;
                }
            }

            public function offsetUnset(mixed $offset): void
            {
                unset($this->items[$offset]);
            }
        }
    }

    if (! class_exists(ServiceProvider::class)) {
        class ServiceProvider
        {
            public $app;

            /** publishes() calls as [paths, groups] (test observability). */
            public static array $published = [];

            /** loadViewsFrom() calls as [path, namespace] (test observability). */
            public static array $views = [];

            public function __construct($app = null)
            {
                $this->app = $app;
            }

            public function publishes(array $paths, $groups = null): void
            {
                self::$published[] = [$paths, $groups];
            }

            public function loadViewsFrom($path, $namespace): void
            {
                self::$views[] = [$path, $namespace];
            }

            public function commands(array $commands): void
            {
            }
        }
    }
}

namespace Illuminate\Console {
    if (! class_exists(Command::class)) {
        class Command
        {
            public const SUCCESS = 0;
            public const FAILURE = 1;

            /** Calls made through call() (test observability). */
            public static array $calls = [];

            /** Lines printed through info()/warn() as [level, message]. */
            public static array $output = [];

            public function call($command, array $arguments = [])
            {
                self::$calls[] = [$command, $arguments];
                return 0;
            }

            public function info($message)
            {
                self::$output[] = ['info', (string) $message];
            }

            public function warn($message)
            {
                self::$output[] = ['warn', (string) $message];
            }
        }
    }
}

namespace Inertia {
    if (! class_exists(Inertia::class)) {
        class Inertia
        {
            /** Shared props recorded in tests; the real class resolves them per request. */
            public static array $shared = [];

            /** Root view recorded by setRootView() (test observability). */
            public static ?string $rootView = null;

            /** Rendered pages as [component, props] (test observability). */
            public static array $rendered = [];

            public static function setRootView($view): void
            {
                static::$rootView = (string) $view;
            }

            public static function share($key, $value = null): void
            {
                if (is_array($key)) {
                    static::$shared = array_merge(static::$shared, $key);
                    return;
                }
                static::$shared[$key] = $value;
            }

            public static function render($component, $props = [])
            {
                self::$rendered[] = [$component, $props];
                return $props;
            }
        }
    }
}

namespace {
    /**
     * Assert without stopping: failures are collected and reported by
     * checkSummary(), so one run shows every broken case in a section.
     */
    function check($condition, string $message = ''): void
    {
        try {
            assert($condition, $message === '' ? 'check failed' : $message);
        } catch (\AssertionError $e) {
            $GLOBALS['quaestor_check_failures'][] = $e->getMessage();
        }
    }

    function checkSummary(): void
    {
        $failures = $GLOBALS['quaestor_check_failures'] ?? [];
        if ($failures !== []) {
            foreach ($failures as $failure) {
                fwrite(STDERR, "FAIL: $failure\n");
            }
            exit(1);
        }
    }

    if (! function_exists('app')) {
        function app($abstract = null)
        {
            $container = $GLOBALS['quaestor_test_app'] ?? null;
            if ($container === null) {
                return null;
            }

            return $abstract === null ? $container : $container->make($abstract);
        }
    }

    if (! function_exists('abort')) {
        function abort($code, $message = '', array $headers = []): never
        {
            throw new \Illuminate\Http\Exceptions\HttpException((int) $code, (string) $message);
        }
    }

    if (! function_exists('redirect')) {
        function redirect($to = null)
        {
            return new class {
                public function with($key, $value = null)
                {
                    return $this;
                }
            };
        }
    }

    if (! function_exists('back')) {
        function back($status = 302, $headers = [], $fallback = false)
        {
            return new class {
                public function withErrors($errors)
                {
                    return $this;
                }

                public function withInput($input = null)
                {
                    return $this;
                }
            };
        }
    }

    if (! function_exists('config')) {
        function config($key = null, $default = null)
        {
            return $GLOBALS['quaestor_test_config'][$key] ?? $default;
        }
    }

    if (! function_exists('public_path')) {
        function public_path($path = ''): string
        {
            $root = rtrim(sys_get_temp_dir(), '/\\');
            return $path === '' ? $root : $root . DIRECTORY_SEPARATOR . ltrim($path, '/\\');
        }
    }

    if (! function_exists('base_path')) {
        function base_path($path = ''): string
        {
            $root = rtrim(sys_get_temp_dir(), '/\\') . DIRECTORY_SEPARATOR . 'quaestor-app';
            return $path === '' ? $root : $root . DIRECTORY_SEPARATOR . ltrim($path, '/\\');
        }
    }

    if (! function_exists('config_path')) {
        function config_path($path = ''): string
        {
            $root = rtrim(sys_get_temp_dir(), '/\\') . DIRECTORY_SEPARATOR . 'quaestor-app' . DIRECTORY_SEPARATOR . 'config';
            return $path === '' ? $root : $root . DIRECTORY_SEPARATOR . ltrim($path, '/\\');
        }
    }

    if (! function_exists('resource_path')) {
        function resource_path($path = ''): string
        {
            $root = rtrim(sys_get_temp_dir(), '/\\') . DIRECTORY_SEPARATOR . 'quaestor-app' . DIRECTORY_SEPARATOR . 'resources';
            return $path === '' ? $root : $root . DIRECTORY_SEPARATOR . ltrim($path, '/\\');
        }
    }

    if (! function_exists('response')) {
        function response()
        {
            return new class {
                public function file($path)
                {
                    return ['type' => 'file', 'path' => $path];
                }
            };
        }
    }
}
