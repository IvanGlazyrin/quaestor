<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;

/**
 * POST {resource}/{id}/actions/{handler}: the universal endpoint for
 * October-style `onXxx` handlers (the Go adapter's action.go + Hooks action
 * registry). A button field declares `attributes.data-request: onSave`, the UI
 * posts to the record's action URL, and a handler registered in
 * `config('quaestor.actions')` answers.
 *
 * Config shape (a handler is any callable, addressed per resource or by the
 * "*" fallback):
 *
 *   'actions' => [
 *       'todos.onSave' => [\App\Actions\SaveTodo::class, 'handle'],
 *       '*.onCheck'    => \App\Actions\Check::class,          // invokable
 *       'todos.onDelete' => ['handler' => ..., 'permission' => 'modelDelete'],
 *   ],
 *
 * The route requires `manage`; the handler additionally requires the
 * resource's `modelUpdate` key unless the entry overrides it with
 * `permission` (a resource permission slot like modelDelete, a literal Gate
 * ability, or '' for none).
 *
 * A handler receives an ActionContext and may return an array with `data`,
 * `redirect` and `flash` keys, which are merged into the JSON envelope:
 * `{ok, handler, data?, redirect?, flash?}`. An unknown handler is a 404, a
 * throwing handler a logged 500.
 */
class ActionController
{
    public function __construct(private SchemaLoader $loader) {}

    public function run(Request $r, string $resource, string $id, string $handler)
    {
        $res = $this->loader->get($resource);
        if ($res === null) {
            abort(404);
        }

        $entry = self::entry(config('quaestor.actions'), $resource, $handler);
        if ($entry === null) {
            return self::error(404, $handler, 'unknown action handler');
        }
        $callable = self::callableOf($entry);
        if ($callable === null) {
            Log::error('quaestor action handler is not callable', ['resource' => $resource, 'handler' => $handler]);

            return self::error(500, $handler, 'action handler is not callable');
        }

        if (! PermissionMiddleware::allows(self::permissionOf($entry, $res))) {
            abort(403);
        }

        try {
            $data = RequestBody::map($r);
        } catch (RequestBodyException $e) {
            return self::error($e->status, $handler, $e->getMessage());
        }

        $table = $res['table'] ?? '';
        try {
            $record = is_string($table) && $table !== '' ? DB::table($table)->where('id', $id)->first() : null;
        } catch (\Throwable $e) {
            Log::error('quaestor action record lookup failed', ['resource' => $resource, 'id' => $id, 'error' => $e->getMessage()]);

            return self::error(500, $handler, 'find error');
        }
        if ($record === null) {
            return self::error(404, $handler, 'record not found');
        }

        $context = new ActionContext($res, $id, $data, $r, (array) $record);
        try {
            $result = $callable($context);
        } catch (\Throwable $e) {
            // Third-party handler code: never let it crash the request, and
            // never send the trace to the client - log it instead.
            Log::error('quaestor action failed', [
                'resource' => $resource,
                'handler' => $handler,
                'error' => $e->getMessage(),
                'exception' => $e,
            ]);

            return self::error(500, $handler, config('app.debug') ? 'action error: ' . $e->getMessage() : 'action error');
        }

        $payload = ['ok' => true, 'handler' => $handler];
        if (is_array($result)) {
            foreach (['data', 'redirect', 'flash'] as $key) {
                if (array_key_exists($key, $result) && $result[$key] !== null) {
                    $payload[$key] = $result[$key];
                }
            }
        }

        return response()->json($payload);
    }

    /**
     * The configured entry for a resource+handler: the exact registration
     * wins over the "*" fallback (the Go adapter's Hooks.Action).
     */
    private static function entry(mixed $actions, string $resource, string $handler): mixed
    {
        if (! is_array($actions)) {
            return null;
        }
        $key = $resource . '.' . $handler;
        if (array_key_exists($key, $actions)) {
            return $actions[$key];
        }
        $wildcard = '*.' . $handler;
        if (array_key_exists($wildcard, $actions)) {
            return $actions[$wildcard];
        }

        return null;
    }

    /** Resolve a config entry to a callable (a map entry carries `handler`). */
    private static function callableOf(mixed $entry): ?callable
    {
        if (is_array($entry) && array_key_exists('handler', $entry)) {
            $entry = $entry['handler'];
        }
        if (is_string($entry) && $entry !== '' && class_exists($entry)) {
            $instance = app($entry);

            return is_callable($instance) ? $instance : null;
        }
        if (is_object($entry) && ! $entry instanceof \Closure && is_callable($entry)) {
            return $entry;
        }
        if (is_array($entry) && is_callable($entry)) {
            return $entry;
        }

        return $entry instanceof \Closure ? $entry : null;
    }

    /** The model permission a handler checks (default: the resource's modelUpdate key). */
    private static function permissionOf(mixed $entry, array $res): ?string
    {
        $override = is_array($entry) && array_key_exists('permission', $entry) ? $entry['permission'] : null;
        if (is_string($override)) {
            return self::permissionKey($res, $override);
        }

        return $res['permissions']['modelUpdate'] ?? null;
    }

    /**
     * A resource permission slot (view/create/update/delete/model*) resolves
     * to the resource's declared key, or null when the app declared none -
     * a missing key means "no permission required", like elsewhere. Anything
     * else is a literal Gate ability.
     */
    private static function permissionKey(array $res, string $name): ?string
    {
        if ($name === '') {
            return null;
        }
        $slots = ['view', 'create', 'update', 'delete', 'modelView', 'modelCreate', 'modelUpdate', 'modelDelete'];
        if (! in_array($name, $slots, true)) {
            return $name;
        }
        $key = $res['permissions'][$name] ?? null;

        return is_string($key) && $key !== '' ? $key : null;
    }

    /** JSON error envelope, the counterpart of the Go adapter's writeActionError. */
    private static function error(int $status, string $handler, string $message)
    {
        return response()->json(['ok' => false, 'handler' => $handler, 'error' => $message], $status);
    }
}
