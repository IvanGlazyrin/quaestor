<?php

namespace Quaestor\LaravelPhp;

/**
 * Pure planning half of list reordering, a port of the Go adapter's
 * reorder.go (parseReorderRequest, planReorder, assignSortOrders,
 * renumberSortOrders). The controller owns HTTP and persistence; this class
 * only turns a decoded body plus the current sort entries into the writes.
 *
 * Entries are `['id' => string, 'order' => ?int, 'valid' => bool]` ordered by
 * the sort column (ties by id); `valid` is false when the stored value is NULL
 * or not an integer.
 */
final class ReorderPlanner
{
    public const KIND_IDS = 'ids';
    public const KIND_POSITION = 'position';
    public const KIND_OCTOBER = 'october';

    /**
     * Parse one reorder body by precedence: ids, then record_ids+sort_orders,
     * then id+position (the Go adapter's order).
     *
     * @param array<string,mixed> $body
     * @return array{kind:string, ids?:list<string>, orders?:list<int>, id?:string, position?:int}
     *
     * @throws ReorderException 400 for a malformed request
     */
    public static function parse(array $body): array
    {
        $raw = self::field($body, 'ids');
        if ($raw !== null) {
            return ['kind' => self::KIND_IDS, 'ids' => self::stringList($raw)];
        }

        $rawIDs = self::field($body, 'record_ids');
        if ($rawIDs !== null) {
            $ids = self::stringList($rawIDs);
            $rawOrders = self::field($body, 'sort_orders');
            if ($rawOrders === null) {
                throw self::invalid('record_ids requires sort_orders');
            }
            $orders = self::intList($rawOrders);
            if (count($ids) !== count($orders)) {
                throw self::invalid('record_ids and sort_orders length mismatch');
            }

            return ['kind' => self::KIND_OCTOBER, 'ids' => $ids, 'orders' => $orders];
        }

        $rawID = $body['id'] ?? null;
        if ($rawID !== null) {
            $rawPosition = $body['position'] ?? null;
            if ($rawPosition === null) {
                throw self::invalid('id requires position');
            }
            [$position, $ok] = self::intValue($rawPosition);
            if (! $ok) {
                throw self::invalid('position must be an integer');
            }
            $id = self::idValue($rawID);
            if ($id === null) {
                throw self::invalid('id must be a string or an integer');
            }

            return ['kind' => self::KIND_POSITION, 'id' => $id, 'position' => $position];
        }

        throw self::invalid('expected ids, record_ids+sort_orders or id+position');
    }

    /**
     * Turn a parsed request into the sort writes and the resulting id order.
     *
     * @param array{kind:string, ids?:list<string>, orders?:list<int>, id?:string, position?:int} $request
     * @param list<array{id:string, order:?int, valid:bool}> $entries
     * @return array{0:list<array{id:string, order:int}>, 1:list<string>}
     *
     * @throws ReorderException 400/404 from the planning
     */
    public static function plan(array $request, array $entries): array
    {
        switch ($request['kind'] ?? '') {
            case self::KIND_IDS:
                $ids = $request['ids'];

                return [self::planIDs($entries, $ids), $ids];
            case self::KIND_POSITION:
                $updates = self::planPosition($entries, $request['id'], $request['position']);

                return [$updates, array_column($updates, 'id')];
            case self::KIND_OCTOBER:
                return [self::planOctober($entries, $request['ids'], $request['orders']), $request['ids']];
            default:
                throw self::invalid('unknown reorder form');
        }
    }

    /**
     * One id or sort value from a request or a database row: a non-empty
     * string, an integer, or an integral float within the exact-integer range.
     * A bool or an object is not an id (stringifying it would silently address
     * another record: true would become "1").
     *
     * @return array{0:?int, 1:bool}
     */
    public static function intValue(mixed $v): array
    {
        if (is_int($v)) {
            return [$v, true];
        }
        if (is_float($v)) {
            if (is_nan($v) || is_infinite($v) || floor($v) !== $v || abs($v) > 9.007199254740992e15) {
                return [null, false];
            }

            return [(int) $v, true];
        }
        if (is_string($v)) {
            $n = self::parseIntString($v);

            return [$n, $n !== null];
        }

        return [null, false];
    }

    /** Read a body key in both plain and PHP-style array form (`ids` / `ids[]`). */
    private static function field(array $body, string $name): mixed
    {
        if (isset($body[$name])) {
            return $body[$name];
        }

        return $body[$name . '[]'] ?? null;
    }

    /** @return list<string> */
    private static function stringList(mixed $raw): array
    {
        if (! is_array($raw) || ! array_is_list($raw)) {
            throw self::invalid('ids must be a list');
        }
        if ($raw === []) {
            throw self::invalid('ids must not be empty');
        }
        $out = [];
        $seen = [];
        foreach ($raw as $item) {
            $id = self::idValue($item);
            if ($id === null) {
                throw self::invalid('invalid id ' . self::describe($item));
            }
            if (isset($seen[$id])) {
                throw self::invalid(sprintf('duplicate id "%s"', $id));
            }
            $seen[$id] = true;
            $out[] = $id;
        }

        return $out;
    }

    /** @return list<int> */
    private static function intList(mixed $raw): array
    {
        if (! is_array($raw) || ! array_is_list($raw)) {
            throw self::invalid('sort_orders must be a list');
        }
        $out = [];
        foreach ($raw as $item) {
            [$n, $ok] = self::intValue($item);
            if (! $ok) {
                throw self::invalid('sort order ' . self::describe($item) . ' is not an integer');
            }
            $out[] = $n;
        }

        return $out;
    }

    private static function idValue(mixed $v): ?string
    {
        if (is_string($v)) {
            return $v === '' ? null : $v;
        }
        if (is_int($v)) {
            return (string) $v;
        }
        if (is_float($v)) {
            [$n, $ok] = self::intValue($v);

            return $ok ? (string) $n : null;
        }

        return null;
    }

    /** An integer from a numeric string, overflow-safe (Go's strconv.ParseInt). */
    private static function parseIntString(string $s): ?int
    {
        $s = trim($s);
        if (preg_match('/^([+-]?)(\d+)$/', $s, $m) !== 1) {
            return null;
        }
        $digits = ltrim($m[2], '0');
        if ($digits === '') {
            return 0;
        }
        $max = (string) PHP_INT_MAX;
        if (strlen($digits) > strlen($max) || (strlen($digits) === strlen($max) && strcmp($digits, $max) > 0)) {
            return null;
        }
        $n = (int) $digits;

        return $m[1] === '-' ? -$n : $n;
    }

    /** Human-readable form of an untrusted value for an error message. */
    private static function describe(mixed $v): string
    {
        if (is_bool($v)) {
            return $v ? 'true' : 'false';
        }
        if ($v === null) {
            return 'null';
        }
        if (is_scalar($v)) {
            return (string) $v;
        }

        return is_array($v) ? 'array' : get_debug_type($v);
    }

    private static function invalid(string $detail): ReorderException
    {
        return new ReorderException(400, 'invalid reorder request: ' . $detail);
    }

    private static function notFound(string $id): ReorderException
    {
        return new ReorderException(404, sprintf('reorder record not found: id "%s"', $id));
    }

    /** @param list<array{id:string, order:?int, valid:bool}> $entries */
    private static function knownIDs(array $entries): array
    {
        $known = [];
        foreach ($entries as $entry) {
            $known[$entry['id']] = true;
        }

        return $known;
    }

    private static function planIDs(array $entries, array $ids): array
    {
        $known = self::knownIDs($entries);
        $targets = [];
        foreach ($ids as $id) {
            if (! isset($known[$id])) {
                throw self::notFound($id);
            }
            $targets[$id] = true;
        }

        return self::assignSortOrders($entries, $targets, $ids);
    }

    private static function planPosition(array $entries, string $id, int $position): array
    {
        $n = count($entries);
        if ($position < 1 || $position > $n) {
            throw self::invalid(sprintf('position %d out of range 1..%d', $position, $n));
        }
        $idx = -1;
        foreach ($entries as $i => $entry) {
            if ($entry['id'] === $id) {
                $idx = $i;
                break;
            }
        }
        if ($idx < 0) {
            throw self::notFound($id);
        }
        $seq = [];
        foreach ($entries as $i => $entry) {
            if ($i !== $idx) {
                $seq[] = $entry['id'];
            }
        }
        // Insert the moved id at its 1-based rank.
        array_splice($seq, $position - 1, 0, [$id]);

        return self::assignSortOrders($entries, self::knownIDs($entries), $seq);
    }

    private static function planOctober(array $entries, array $ids, array $orders): array
    {
        $known = self::knownIDs($entries);
        $updates = [];
        foreach ($ids as $i => $id) {
            if (! isset($known[$id])) {
                throw self::notFound($id);
            }
            $updates[] = ['id' => $id, 'order' => $orders[$i]];
        }

        return $updates;
    }

    /**
     * Distribute the current sort values of the target records over the
     * requested sequence. Distinct values are permuted (a move swaps values
     * instead of renumbering the page). Duplicated or NULL values would make
     * the permutation a no-op, so the whole table is renumbered along the
     * desired global order instead.
     */
    private static function assignSortOrders(array $entries, array $targets, array $seq): array
    {
        $values = [];
        $allValid = true;
        foreach ($entries as $entry) {
            if (! isset($targets[$entry['id']])) {
                continue;
            }
            if ($entry['valid']) {
                $values[] = $entry['order'];
            } else {
                $allValid = false;
            }
        }

        if ($allValid && count($values) === count($seq) && self::allDistinct($values)) {
            $updates = [];
            foreach ($seq as $i => $id) {
                $updates[] = ['id' => $id, 'order' => $values[$i]];
            }

            return $updates;
        }

        return self::renumberSortOrders($entries, $targets, $seq);
    }

    /**
     * Assign consecutive values to the whole table in the desired global
     * order (the entries order with the target records replaced by seq in
     * place), writing only values that actually change.
     */
    private static function renumberSortOrders(array $entries, array $targets, array $seq): array
    {
        $desired = [];
        $next = 0;
        $limit = count($seq);
        foreach ($entries as $entry) {
            if (isset($targets[$entry['id']]) && $next < $limit) {
                $desired[] = $seq[$next++];
                continue;
            }
            $desired[] = $entry['id'];
        }

        $current = [];
        foreach ($entries as $entry) {
            $current[$entry['id']] = $entry;
        }

        $updates = [];
        foreach ($desired as $i => $id) {
            $cur = $current[$id] ?? null;
            if ($cur !== null && $cur['valid'] && $cur['order'] === $i) {
                continue;
            }
            $updates[] = ['id' => $id, 'order' => $i];
        }

        return $updates;
    }

    private static function allDistinct(array $values): bool
    {
        return count(array_unique($values)) === count($values);
    }
}
