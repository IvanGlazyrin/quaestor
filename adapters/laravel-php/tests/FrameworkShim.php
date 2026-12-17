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

    if (! class_exists(Route::class)) {
        /** Recording Route facade: registrations keep their uri without prefix. */
        class Route
        {
            /** @var list<RouteRegistration> */
            public static array $registered = [];

            /** @var list<mixed> */
            private static array $groupMiddleware = [];

            public static function middleware($middleware): RouteGroup
            {
                return new RouteGroup((array) $middleware);
            }

            public static function __callStatic($method, $args)
            {
                return self::register((string) $method, (string) $args[0], self::$groupMiddleware);
            }

            public static function register(string $method, string $uri, array $middleware): RouteRegistration
            {
                return new RouteRegistration($method, $uri, $middleware);
            }

            public static function group(array $middleware, callable $routes): void
            {
                self::$groupMiddleware = $middleware;
                try {
                    $routes();
                } finally {
                    self::$groupMiddleware = [];
                }
            }
        }

        class RouteGroup
        {
            public function __construct(private array $middleware)
            {
            }

            public function prefix(string $prefix): self
            {
                return $this;
            }

            public function group(callable $routes): void
            {
                Route::group($this->middleware, $routes);
            }

            public function __call($method, $args)
            {
                return Route::register($method, (string) ($args[0] ?? ''), $this->middleware);
            }
        }

        class RouteRegistration
        {
            /** @var list<mixed> */
            public array $middleware;

            public function __construct(public string $method, public string $uri, array $groupMiddleware)
            {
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
                return $this;
            }
        }
    }
}

namespace Illuminate\Support {
    if (! class_exists(ServiceProvider::class)) {
        class ServiceProvider
        {
            public $app;

            public function __construct($app = null)
            {
                $this->app = $app;
            }

            public function publishes(array $paths, $groups = null): void
            {
            }

            public function commands(array $commands): void
            {
            }
        }
    }
}

namespace {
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
}
