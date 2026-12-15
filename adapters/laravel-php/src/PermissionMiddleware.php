<?php

namespace Quaestor\LaravelPhp;

use Closure;
use Illuminate\Http\Request;

/** Enforce a string permission key on the resource. */
class PermissionMiddleware
{
    public function handle(Request $request, Closure $next, string $action = 'view')
    {
        // Upload routes have no {resource} segment; the UI scopes them with ?resource=.
        $resource = $request->route('resource') ?? $request->query('resource');
        $resource = is_string($resource) ? $resource : '';
        $loader = app(SchemaLoader::class);
        $res = $loader->get($resource);
        $key = $res['permissions'][$action] ?? null;

        if (! self::allows($key)) {
            abort(403);
        }

        return $next($request);
    }

    /**
     * A missing key means the app declared no permission for this action, so
     * access is allowed. A declared key must pass Laravel's `Gate`: Gate denies
     * abilities it does not know about, and a broken Gate must never fail open.
     */
    public static function allows(?string $key): bool
    {
        if (! $key) {
            return true;
        }
        try {
            return \Illuminate\Support\Facades\Gate::allows($key);
        } catch (\Throwable) {
            return false;
        }
    }
}
