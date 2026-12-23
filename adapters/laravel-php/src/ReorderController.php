<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

/**
 * POST {resource}/reorder: the Quaestor version of October's reorder
 * controller for the `Sortable` trait (the Go adapter's reorder.go).
 *
 * A resource opts in with `list.reorder: true` (and optionally
 * `list.reorderColumn`, default sort_order). Accepted bodies (JSON object or
 * url-encoded form):
 *
 *   - {"ids": [...]}                       new order of the listed records; their
 *     current sort values are permuted, so records on other pages keep theirs;
 *   - {"record_ids": [...], "sort_orders": [...]}  October's october.reorder.js
 *     wire form: each record is written the posted sort value;
 *   - {"id": 7, "position": 3}             move one record to the absolute
 *     1-based rank in the reorder column order.
 *
 * `ids` wins when several forms are present. The read runs inside the write
 * transaction (rows locked where the driver supports it), so the planned
 * values cannot change between planning and saving.
 */
class ReorderController
{
    /** Sort column used when a resource enables reordering without naming one. */
    public const DEFAULT_REORDER_COLUMN = 'sort_order';

    public function __construct(private SchemaLoader $loader) {}

    public function reorder(Request $r, string $resource)
    {
        $res = $this->loader->get($resource);
        if ($res === null) {
            abort(404);
        }
        // The resource did not opt in: the endpoint exists but does nothing.
        if (($res['list']['reorder'] ?? false) !== true) {
            return self::error(400, 'reorder is not enabled for this resource');
        }
        $column = $res['list']['reorderColumn'] ?? null;
        $column = is_string($column) && $column !== '' ? $column : self::DEFAULT_REORDER_COLUMN;
        // Defense in depth: the schema loader rejects an invalid column, but
        // a hand-built resource array may still reach the controller.
        if (! is_string($column) || ! QueryBuilder::isValidIdentifier($column)) {
            return self::error(500, 'invalid reorder column');
        }
        $table = $res['table'] ?? '';
        if (! is_string($table) || ! QueryBuilder::isValidIdentifier($table)) {
            return self::error(500, 'invalid resource table');
        }

        try {
            $body = RequestBody::map($r);
            $request = ReorderPlanner::parse($body);
        } catch (RequestBodyException|ReorderException $e) {
            return self::error($e->status, $e->getMessage());
        }

        // The schema loader has no database access: the column is checked on
        // the request instead of at load time.
        if (! Schema::hasColumn($table, $column)) {
            return self::error(500, sprintf('reorder column "%s" does not exist in table "%s"', $column, $table));
        }

        $ids = [];
        try {
            DB::transaction(function () use ($table, $column, $request, &$ids) {
                $entries = self::entries($table, $column);
                [$updates, $ids] = ReorderPlanner::plan($request, $entries);
                foreach ($updates as $update) {
                    DB::table($table)->where('id', $update['id'])->update([$column => $update['order']]);
                }
            });
        } catch (ReorderException $e) {
            return self::error($e->status, $e->getMessage());
        } catch (\Throwable $e) {
            report($e);

            return self::error(500, config('app.debug') ? 'reorder failed: ' . $e->getMessage() : 'reorder failed');
        }

        // An Inertia request gets a redirect back to the list with a flash;
        // the JSON envelope is for direct (fetch/axios) callers.
        if ($r->header('X-Inertia')) {
            return redirect(QuaestorServiceProvider::baseUrl() . '/' . $res['resource'])
                ->with('success', 'Порядок сохранён.');
        }

        return response()->json(['ok' => true, 'ids' => $ids]);
    }

    /**
     * Every record ordered by the sort column (ties by id) with its current
     * value. Runs inside the reorder transaction: lockForUpdate() adds
     * SELECT ... FOR UPDATE on Postgres/MySQL and is a no-op on SQLite, which
     * has no row locks and serializes writers instead.
     *
     * @return list<array{id:string, order:?int, valid:bool}>
     */
    private static function entries(string $table, string $column): array
    {
        $rows = DB::table($table)
            ->select(['id', $column])
            ->orderBy($column)
            ->orderBy('id')
            ->lockForUpdate()
            ->get();

        $out = [];
        foreach ($rows as $row) {
            $row = (array) $row;
            [$order, $valid] = ReorderPlanner::intValue($row[$column] ?? null);
            $out[] = ['id' => (string) $row['id'], 'order' => $order, 'valid' => $valid];
        }

        return $out;
    }

    /** JSON error envelope, the counterpart of the Go adapter's writeReorderError. */
    private static function error(int $status, string $message)
    {
        return response()->json(['ok' => false, 'error' => $message], $status);
    }
}
