<?php

namespace Quaestor\LaravelPhp;

use Closure;
use Illuminate\Http\Request;

/** Enforce a string permission key on the resource. */
class PermissionMiddleware
{
    public function handle(Request $request, Closure $next, string $action = 'view')
    {
        $resource = $request->route('resource');
        $loader = app(SchemaLoader::class);
        $res = $loader->get((string) $resource);
        $key = $res['permissions'][$action] ?? null;

        // no key => allowed; app wires its own authorizer on `Gate`
        if ($key && !$this->authorize($request, $key)) {
            abort(403);
        }

        return $next($request);
    }

    private function authorize(Request $request, string $key): bool
    {
        // Laravel apps: `Gate::allows($key)`; default allow if Gate has no such check
        try {
            return \Illuminate\Support\Facades\Gate::allows($key);
        } catch (\Throwable) {
            return true;
        }
    }
}
