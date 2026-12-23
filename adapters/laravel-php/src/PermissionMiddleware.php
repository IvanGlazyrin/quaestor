<?php

namespace Quaestor\LaravelPhp;

use Closure;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Facade;

/** Enforce a string permission key on the resource. */
class PermissionMiddleware
{
    public function handle(Request $request, Closure $next, string $action = 'view')
    {
        // Upload routes have no {resource} segment; the UI scopes them with ?resource=.
        $fromRoute = $request->route('resource');
        $resource = $fromRoute ?? $request->query('resource');
        $resource = is_string($resource) ? $resource : '';
        $res = $resource === '' ? null : app(SchemaLoader::class)->get($resource);

        // An unknown {resource} route falls through to the controller's 404,
        // matching the Go adapter's RequireModel guard.
        if ($res === null && $fromRoute !== null && $resource !== '') {
            return $next($request);
        }

        // October `requiredPermissions` gate every action of the resource,
        // before the action key (mirrors the Go reference's requirePermission).
        if ($res !== null && ! self::requiredAllows($res)) {
            abort(403);
        }

        if (! self::allowsUnscoped($res, $action, self::gateConfigured())) {
            abort(403);
        }

        return $next($request);
    }

    /**
     * Every `requiredPermissions` entry must pass. An unresolved resource has
     * nothing to require (upload/serve endpoints), matching the Go adapter.
     */
    public static function requiredAllows(?array $res): bool
    {
        foreach ((array) ($res['requiredPermissions'] ?? []) as $required) {
            if (is_string($required) && $required !== '' && ! self::allows($required)) {
                return false;
            }
        }
        return true;
    }

    /**
     * Declared permission keys the current user holds - the `permissions`
     * shared prop the UI uses for per-item visibility hints.
     *
     * @return list<string>
     */
    public static function granted(array $res): array
    {
        $out = [];
        foreach ((array) ($res['permissions'] ?? []) as $key) {
            if (is_string($key) && $key !== '' && self::allows($key)) {
                $out[] = $key;
            }
        }
        return array_values(array_unique($out));
    }

    /**
     * Decision when the resource may not resolve (upload/serve endpoints).
     * With a resource its declared key decides; without one, fail closed when
     * a Gate is configured (mirrors Go authorizeUpload) and stay open only
     * when there is no checker at all.
     */
    public static function allowsUnscoped(?array $res, string $action, bool $gateConfigured): bool
    {
        if ($res !== null) {
            return self::allows($res['permissions'][$action] ?? null);
        }

        return ! $gateConfigured;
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

    /** Whether a Laravel Gate is available to answer permission checks. */
    public static function gateConfigured(): bool
    {
        try {
            $app = Facade::getFacadeApplication();
            // Real Laravel binds the Gate as the contract (and never as the
            // string 'gate'); older/shim containers only have 'gate'.
            return $app !== null && (
                $app->bound('gate')
                || $app->bound(\Illuminate\Contracts\Auth\Access\Gate::class)
            );
        } catch (\Throwable) {
            return false;
        }
    }
}
