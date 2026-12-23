<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Database\QueryException;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;

/**
 * RelationManager endpoints for form relation fields, mirroring the Go
 * adapter's relation_controller.go:
 *
 * - GET    {resource}/{id}/{relation}                 attached + available
 * - POST   {resource}/{id}/{relation}                 attach ids / create related
 * - PUT    {resource}/{id}/{relation}/{relatedId}     pivot / related update
 * - DELETE {resource}/{id}/{relation}/{relatedId}     detach / delete related
 *
 * Responses are JSON `{attached, available}`; the UI talks to these endpoints
 * directly (useRelationActions), not through Inertia. Route middleware guards
 * permissions: manage for reads, manage + modelCreate/modelUpdate/modelDelete
 * for writes.
 */
class RelationController
{
    private RelationRepository $relations;

    public function __construct(private SchemaLoader $loader)
    {
        $this->relations = new RelationRepository();
    }

    public function relationIndex(Request $r, string $resource, string $id, string $relation): JsonResponse
    {
        $rc = $this->context($r, $resource, $id, $relation);
        try {
            return response()->json($this->data($rc));
        } catch (\InvalidArgumentException|QueryException) {
            // A broken relation query is a server-side failure, like Go's 500.
            abort(500);
        }
    }

    public function relationStore(Request $r, string $resource, string $id, string $relation): JsonResponse
    {
        $rc = $this->context($r, $resource, $id, $relation);
        $body = $r->all();
        $hasAttach = array_key_exists('attach', $body);
        $hasData = array_key_exists('data', $body);
        if (! $hasAttach && ! $hasData) {
            abort(400, 'attach or data required');
        }

        if ($hasData) {
            // Check before any side effect: a forbidden create must not run
            // after the attach loop already wrote pivot rows.
            if (! self::actionAllowed($rc->manager, 'create')) {
                abort(403);
            }
            if (! self::isMap($body['data'])) {
                abort(400, 'data must be an object');
            }
        }

        $ids = null;
        $pivot = null;
        if ($hasAttach) {
            $ids = self::relationIds($body['attach']);
            if ($ids === null) {
                abort(400, 'attach must be an id or a list of ids');
            }
            if (array_key_exists('pivot', $body)) {
                if (! self::isMap($body['pivot'])) {
                    abort(400, 'pivot must be an object');
                }
                $pivot = $body['pivot'];
            }
        }

        $this->mutate(function () use ($rc, $ids, $pivot, $hasData, $body) {
            if ($ids !== null) {
                $this->relations->attachMany($rc, $ids, $pivot);
            }
            if ($hasData) {
                $this->relations->createRelated($rc, $body['data']);
            }
        });

        return response()->json($this->data($rc));
    }

    public function relationUpdate(Request $r, string $resource, string $id, string $relation, string $relatedId): JsonResponse
    {
        $rc = $this->context($r, $resource, $id, $relation);
        $body = $r->all();
        $updated = false;

        if (array_key_exists('pivot', $body)) {
            if (! self::isMap($body['pivot'])) {
                abort(400, 'pivot must be an object');
            }
            $this->mutate(fn () => $this->relations->updatePivot($rc, $relatedId, $body['pivot']));
            $updated = true;
        }
        if (array_key_exists('data', $body)) {
            if (! self::isMap($body['data'])) {
                abort(400, 'data must be an object');
            }
            $this->mutate(fn () => $this->relations->updateRelated($rc, $relatedId, $body['data']));
            $updated = true;
        }
        if (! $updated) {
            // Backwards compatible: the request body itself is the record.
            $this->mutate(fn () => $this->relations->updateRelated($rc, $relatedId, $body));
        }

        return response()->json($this->data($rc));
    }

    public function relationDestroy(Request $r, string $resource, string $id, string $relation, string $relatedId): JsonResponse
    {
        $rc = $this->context($r, $resource, $id, $relation);
        // allowDetach=false also blocks removing related records: for children
        // the only way to remove a row from this manager is deleting it.
        if (! self::actionAllowed($rc->manager, 'detach')) {
            abort(403);
        }

        $this->mutate(function () use ($rc, $relatedId) {
            if (in_array($rc->manager['kind'], ['belongsToMany', 'morphToMany'], true)) {
                $this->relations->detach($rc, $relatedId);
            } else {
                $this->relations->deleteRelated($rc, $relatedId);
            }
        });

        return response()->json($this->data($rc));
    }

    /**
     * Resolve the resource and its RelationManager field named by the URL.
     * An unknown resource or relation is a 404, like the Go adapter.
     */
    private function context(Request $r, string $resource, string $id, string $relation): RelationContext
    {
        $res = $this->loader->get($resource);
        if ($res === null) {
            abort(404);
        }

        $manager = null;
        foreach (QueryBuilder::flattenFields($res['form'] ?? null) as $name => $field) {
            $candidate = is_array($field) ? ($field['relationManager'] ?? null) : null;
            if ($name === $relation && is_array($candidate) && $candidate !== []) {
                $manager = $candidate;
                break;
            }
        }
        if ($manager === null) {
            abort(404);
        }

        $related = null;
        $relatedName = $manager['resource'] ?? null;
        if (is_string($relatedName) && $relatedName !== '') {
            $related = $this->loader->get($relatedName);
        }

        [$limit, $offset, $search] = self::relationPage($r);

        return new RelationContext($manager, $res, $id, $related, $limit, $offset, $search);
    }

    /** @return array{attached:list<array<string,mixed>>,available:list<array{value:mixed,label:string}>} */
    private function data(RelationContext $rc): array
    {
        return [
            'attached' => $this->relations->related($rc),
            'available' => $this->relations->available($rc),
        ];
    }

    /**
     * Paging/search controls from the query string: perPage (default 50,
     * capped at 200), page and q (search falls back to `search`).
     *
     * @return array{0:int,1:int,2:string}
     */
    public static function relationPage(Request $r): array
    {
        $query = $r->query();
        $scalar = fn (string $key) => is_scalar($query[$key] ?? null) ? $query[$key] : null;

        $perPage = $scalar('perPage');
        $perPage = is_numeric($perPage) ? (int) $perPage : 0;
        $perPage = $perPage > 0 ? min($perPage, RelationContext::MAX_LIMIT) : RelationContext::DEFAULT_LIMIT;

        $page = $scalar('page');
        $page = is_numeric($page) ? (int) $page : 1;
        $page = max(1, min(QueryBuilder::MAX_PAGE, $page));

        $search = $scalar('q');
        if (! is_string($search) || trim($search) === '') {
            $search = $scalar('search');
        }
        $search = is_string($search) ? trim($search) : (is_int($search) || is_float($search) ? trim((string) $search) : '');

        return [$perPage, ($page - 1) * $perPage, $search];
    }

    /** RelationManager flags enforced server-side (the UI hiding is not auth). */
    private static function actionAllowed(array $manager, string $action): bool
    {
        return match ($action) {
            'create' => ($manager['allowCreate'] ?? null) !== false,
            'detach' => ($manager['allowDetach'] ?? null) !== false,
            default => false,
        };
    }

    /**
     * Accepts an id or a list of ids (["1","2"], [1,2], "1"); nested arrays,
     * booleans, maps and empty ids are rejected.
     *
     * @return list<string>|null
     */
    private static function relationIds(mixed $value): ?array
    {
        if (is_string($value) || is_int($value) || is_float($value)) {
            $value = [$value];
        }
        if (! is_array($value) || ! array_is_list($value)) {
            return null;
        }
        $out = [];
        foreach ($value as $item) {
            if (! is_scalar($item) || is_bool($item)) {
                return null;
            }
            $id = (string) $item;
            if ($id === '') {
                return null;
            }
            $out[] = $id;
        }

        return $out;
    }

    /**
     * A JSON object payload: associative, or empty (json_decode('{}') is []).
     * A non-empty list is an array where an object belongs.
     */
    private static function isMap(mixed $value): bool
    {
        return is_array($value) && ($value === [] || ! array_is_list($value));
    }

    /** Run a write as one transaction; a failed write is a 400 payload error. */
    private function mutate(callable $fn): void
    {
        try {
            DB::transaction($fn);
        } catch (QueryException) {
            // Never echo the SQL/bindings of a failed query back to the client.
            abort(400, 'relation write failed');
        } catch (\InvalidArgumentException $e) {
            abort(400, $e->getMessage());
        }
    }
}
