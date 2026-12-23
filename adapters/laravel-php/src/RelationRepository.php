<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Database\Query\Builder;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

/**
 * Relation reads and writes for RelationManager form fields, through the
 * Laravel query builder (driver grammar quotes identifiers, values stay
 * bindings). Mirrors the Go adapter's relation_repository.go:
 *
 * - pivot kinds (belongsToMany, morphToMany) join the pivot and expose its
 *   fields as `_pivot`;
 * - hasMany / hasOne / morphMany read children by FK (and morph type);
 * - belongsTo / morphTo read the target through the owner's FK / morph pair.
 *
 * Every table and column comes from YAML and is validated as an identifier
 * before it reaches SQL; the related resource schema, when it resolves,
 * whitelists selected and writable columns exactly like the CRUD path.
 */
final class RelationRepository
{
    private const PIVOT_KINDS = ['belongsToMany', 'morphToMany'];

    private const MORPH_KINDS = ['morphMany', 'morphToMany'];

    /** Kinds whose related rows are owned through a FK (and morph type). */
    private const OWNER_KINDS = ['hasMany', 'hasOne', 'morphMany'];

    /**
     * Attached records of the relation, with `_pivot` for pivot kinds.
     *
     * @return list<array<string,mixed>>
     */
    public function related(RelationContext $rc): array
    {
        $this->validate($rc);
        $kind = (string) $rc->manager['kind'];

        if (in_array($kind, self::PIVOT_KINDS, true)) {
            return $this->relatedPivot($rc);
        }
        if (in_array($kind, self::OWNER_KINDS, true)) {
            return $this->relatedOwned($rc);
        }
        if ($kind === 'belongsTo') {
            return $this->relatedBelongsTo($rc);
        }
        if ($kind === 'morphTo') {
            return $this->relatedMorphTo($rc);
        }
        throw new \InvalidArgumentException('relation kind ' . $kind . ': not implemented');
    }

    /**
     * Attachable options (value + label) for pivot kinds; other kinds select
     * nothing and return an empty list, like the Go reference.
     *
     * @return list<array{value:mixed,label:string}>
     */
    public function available(RelationContext $rc): array
    {
        $this->validate($rc);
        $m = $rc->manager;
        if (! in_array($m['kind'], self::PIVOT_KINDS, true)) {
            return [];
        }
        $key = $this->relatedKey($m);
        $label = $this->relatedLabel($m);

        $q = DB::table($m['relatedTable'] . ' as r')
            ->select(['r.' . $key, 'r.' . $label])
            ->whereNotIn('r.' . $key, function ($sub) use ($m, $rc) {
                $sub->select($m['pivotRelatedKey'])
                    ->from($m['pivotTable'])
                    ->where($m['pivotForeignKey'], $rc->ownerId);
                if ($m['kind'] === 'morphToMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
                    $sub->where($m['morphName'] . '_type', $this->ownerMorphType($rc));
                }
            });

        $search = trim($rc->search);
        if ($search !== '') {
            $like = '%' . self::escapeLike(Str::lower($search)) . '%';
            $q->whereRaw(
                '(LOWER(' . $this->textCast('r.' . $label) . ") LIKE ? ESCAPE '!'"
                . ' OR LOWER(' . $this->textCast('r.' . $key) . ") LIKE ? ESCAPE '!')",
                [$like, $like]
            );
        }

        $q->orderBy('r.' . $label)->orderBy('r.' . $key)->orderBy('r.id');
        [$limit, $offset] = $rc->page();
        if ($limit > 0) {
            $q->limit($limit)->offset($offset);
        }

        $out = [];
        foreach ($q->get() as $row) {
            $row = (array) $row;
            $out[] = [
                'value' => $row[$key] ?? null,
                'label' => is_scalar($row[$label] ?? null) ? (string) $row[$label] : '',
            ];
        }

        return $out;
    }

    /**
     * Attach every id or none: the loop shares one transaction, so a later
     * failure rolls the earlier pivot rows back (audit A15 in the Go adapter).
     *
     * @param list<string> $ids
     * @param array<string,mixed>|null $pivot
     */
    public function attachMany(RelationContext $rc, array $ids, ?array $pivot): void
    {
        $this->validate($rc);
        foreach ($ids as $id) {
            if (! is_string($id) || $id === '') {
                throw new \InvalidArgumentException('attach: related id required');
            }
        }
        DB::transaction(function () use ($rc, $ids, $pivot) {
            foreach ($ids as $id) {
                $this->attach($rc, $id, $pivot);
            }
        });
    }

    /** Attach one related id (pivot row, or the owner's FK / morph pair). */
    public function attach(RelationContext $rc, string $relatedId, ?array $pivot): void
    {
        $this->validate($rc);
        if ($relatedId === '') {
            throw new \InvalidArgumentException('attach: related id required');
        }
        $m = $rc->manager;
        $kind = (string) $m['kind'];

        if ($kind === 'belongsTo') {
            DB::table($rc->owner['table'])
                ->where('id', $rc->ownerId)
                ->update([$m['foreignKey'] => $relatedId]);

            return;
        }
        if ($kind === 'morphTo') {
            [$typeColumn, $type] = $this->morphToType($rc);
            DB::table($rc->owner['table'])
                ->where('id', $rc->ownerId)
                ->update([$this->morphToIdColumn($m) => $relatedId, $typeColumn => $type]);

            return;
        }
        if (! in_array($kind, self::PIVOT_KINDS, true)) {
            throw new \InvalidArgumentException('attach: not a pivot relation');
        }

        $row = [
            $m['pivotForeignKey'] => $rc->ownerId,
            $m['pivotRelatedKey'] => $relatedId,
        ];
        if ($kind === 'morphToMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            $row[$m['morphName'] . '_type'] = $this->ownerMorphType($rc);
        }
        foreach ($this->pivotFields($m) as $field) {
            $name = (string) ($field['name'] ?? '');
            if (! QueryBuilder::isValidIdentifier($name)) {
                continue;
            }
            $row[$name] = self::encodeValue($pivot[$name] ?? null);
        }
        DB::table($m['pivotTable'])->insert($row);
    }

    /** Detach one related id (delete the pivot row, or clear the owner pair). */
    public function detach(RelationContext $rc, string $relatedId): void
    {
        $this->validate($rc);
        $m = $rc->manager;
        $kind = (string) $m['kind'];

        if ($kind === 'belongsTo') {
            DB::table($rc->owner['table'])->where('id', $rc->ownerId)->update([$m['foreignKey'] => null]);

            return;
        }
        if ($kind === 'morphTo') {
            $clear = [$this->morphToIdColumn($m) => null];
            if ($this->morphToTypeColumn($m) !== '') {
                $clear[$this->morphToTypeColumn($m)] = null;
            }
            DB::table($rc->owner['table'])->where('id', $rc->ownerId)->update($clear);

            return;
        }
        if (! in_array($kind, self::PIVOT_KINDS, true)) {
            throw new \InvalidArgumentException('detach: not a pivot relation');
        }

        $q = DB::table($m['pivotTable'])
            ->where($m['pivotForeignKey'], $rc->ownerId)
            ->where($m['pivotRelatedKey'], $relatedId);
        if ($kind === 'morphToMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            $q->where($m['morphName'] . '_type', $this->ownerMorphType($rc));
        }
        $q->delete();
    }

    /**
     * Write whitelisted pivot columns of an already attached row. Columns
     * absent from the payload (or null) are skipped: a pivot value is never
     * overwritten with NULL by an unrelated update.
     *
     * @param array<string,mixed> $pivot
     */
    public function updatePivot(RelationContext $rc, string $relatedId, array $pivot): void
    {
        $this->validate($rc);
        $m = $rc->manager;
        if (! in_array($m['kind'], self::PIVOT_KINDS, true)) {
            throw new \InvalidArgumentException('update pivot: not a pivot relation');
        }
        if ($relatedId === '') {
            throw new \InvalidArgumentException('update pivot: related id required');
        }

        $sets = [];
        foreach ($this->pivotFields($m) as $field) {
            $name = (string) ($field['name'] ?? '');
            if (! QueryBuilder::isValidIdentifier($name) || ! array_key_exists($name, $pivot) || $pivot[$name] === null) {
                continue;
            }
            $sets[$name] = self::encodeValue($pivot[$name]);
        }
        if ($sets === []) {
            return;
        }

        $q = DB::table($m['pivotTable'])
            ->where($m['pivotForeignKey'], $rc->ownerId)
            ->where($m['pivotRelatedKey'], $relatedId);
        if ($m['kind'] === 'morphToMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            $q->where($m['morphName'] . '_type', $this->ownerMorphType($rc));
        }
        $q->update($sets);
    }

    /**
     * Create a related record: children get the owner FK (and morph type),
     * pivot / belongsTo rows are created and then attached. A morphTo target
     * is refused - its type comes from the owner, not from the payload.
     */
    public function createRelated(RelationContext $rc, array $data): mixed
    {
        $this->validate($rc);
        $m = $rc->manager;
        $kind = (string) $m['kind'];
        if ($kind === 'morphTo') {
            throw new \InvalidArgumentException('create related: morphTo does not create records; attach an existing related record');
        }

        $values = QueryBuilder::encodeValues($this->safePayload($rc, $data));
        if (in_array($kind, self::OWNER_KINDS, true)) {
            $values[$m['foreignKey']] = $rc->ownerId;
            if ($kind === 'morphMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
                $values[$m['morphName'] . '_type'] = $this->ownerMorphType($rc);
            }
            if ($kind === 'hasOne' && DB::table($m['relatedTable'])->where($m['foreignKey'], $rc->ownerId)->exists()) {
                throw new \InvalidArgumentException('create related: hasOne already has a record for this owner; update it instead');
            }
        }
        if ($values === []) {
            throw new \InvalidArgumentException('create related: no writable columns');
        }

        $id = DB::table($m['relatedTable'])->insertGetId($values);
        if (in_array($kind, self::PIVOT_KINDS, true) || $kind === 'belongsTo') {
            $this->attach($rc, (string) $id, null);
        }

        return $id;
    }

    /**
     * Update a related record through its owner: the row must belong to this
     * owner (FK / pivot attachment / owner FK) and ownership columns are never
     * payload-writable.
     */
    public function updateRelated(RelationContext $rc, string $relatedId, array $data): void
    {
        $this->validate($rc);
        $m = $rc->manager;
        $safe = $this->relatedSafeColumns($rc);
        $blocked = ['id' => true];
        if (is_string($m['foreignKey'] ?? null)) {
            $blocked[$m['foreignKey']] = true;
        }
        if (is_string($m['morphName'] ?? null)) {
            $blocked[$m['morphName'] . '_type'] = true;
        }

        $values = [];
        foreach ($data as $key => $value) {
            if (is_string($key) && isset($safe[$key]) && ! isset($blocked[$key])) {
                $values[$key] = $value;
            }
        }

        $effectiveId = $this->resolveOwnedRelated($rc, $relatedId)['id'];
        if ($values === []) {
            return;
        }

        $q = DB::table($m['relatedTable'])->where('id', $effectiveId);
        $this->scopeToOwner($q, $rc);
        $q->update(QueryBuilder::encodeValues($values));
    }

    /**
     * Remove a related row through its owner: pivot rows are detached (the
     * related record survives), belongsTo / morphTo clear the owner pair and
     * delete the target, children are deleted by owner scope.
     */
    public function deleteRelated(RelationContext $rc, string $relatedId): void
    {
        $this->validate($rc);
        $m = $rc->manager;
        $owned = $this->resolveOwnedRelated($rc, $relatedId);

        if (in_array($m['kind'], self::PIVOT_KINDS, true)) {
            // The pivot row is addressed by the related-key value, not the row id.
            $this->detach($rc, $owned['pivot']);

            return;
        }
        if ($m['kind'] === 'belongsTo' || $m['kind'] === 'morphTo') {
            $this->detach($rc, $owned['id']);
        }

        $q = DB::table($m['relatedTable'])->where('id', $owned['id']);
        $this->scopeToOwner($q, $rc);
        $q->delete();
    }

    /** @return list<array<string,mixed>> */
    private function relatedPivot(RelationContext $rc): array
    {
        $m = $rc->manager;
        $q = DB::table($m['relatedTable'] . ' as r')
            ->join($m['pivotTable'] . ' as p', 'p.' . $m['pivotRelatedKey'], '=', 'r.' . $this->relatedKey($m))
            ->where('p.' . $m['pivotForeignKey'], $rc->ownerId);
        if ($m['kind'] === 'morphToMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            $q->where('p.' . $m['morphName'] . '_type', $this->ownerMorphType($rc));
        }

        $select = $this->relatedSelect($rc, 'r');
        $pivotFields = $this->pivotFields($m);
        foreach ($pivotFields as $field) {
            $name = (string) ($field['name'] ?? '');
            if (QueryBuilder::isValidIdentifier($name)) {
                $select[] = 'p.' . $name . ' as __pivot_' . $name;
            }
        }
        $q->select($select)->orderBy('r.' . $this->relatedKey($m))->orderBy('r.id');

        [$limit, $offset] = $rc->page();
        if ($limit > 0) {
            $q->limit($limit)->offset($offset);
        }

        $records = [];
        foreach ($q->get() as $row) {
            $records[] = $this->decodeRelated($rc, (array) $row);
        }

        return $this->shapePivot($records, $pivotFields);
    }

    /** @return list<array<string,mixed>> */
    private function relatedOwned(RelationContext $rc): array
    {
        $m = $rc->manager;
        $q = DB::table($m['relatedTable'])
            ->select($this->relatedSelect($rc, ''))
            ->where($m['foreignKey'], $rc->ownerId);
        if ($m['kind'] === 'morphMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            $q->where($m['morphName'] . '_type', $this->ownerMorphType($rc));
        }
        $q->orderBy('id');
        if ($m['kind'] === 'hasOne') {
            $q->limit(1);
        } else {
            [$limit, $offset] = $rc->page();
            if ($limit > 0) {
                $q->limit($limit)->offset($offset);
            }
        }

        return $q->get()->map(fn ($row) => $this->decodeRelated($rc, (array) $row))->all();
    }

    /** @return list<array<string,mixed>> */
    private function relatedBelongsTo(RelationContext $rc): array
    {
        $m = $rc->manager;
        $q = DB::table($m['relatedTable'] . ' as r')
            ->select($this->relatedSelect($rc, 'r'))
            ->whereIn('r.id', function ($sub) use ($m, $rc) {
                $sub->select($m['foreignKey'])->from($rc->owner['table'])->where('id', $rc->ownerId);
            });

        return $q->get()->map(fn ($row) => $this->decodeRelated($rc, (array) $row))->all();
    }

    /** @return list<array<string,mixed>> */
    private function relatedMorphTo(RelationContext $rc): array
    {
        $m = $rc->manager;
        [$typeColumn, $type] = $this->morphToType($rc);
        $idColumn = $this->morphToIdColumn($m);
        $q = DB::table($m['relatedTable'] . ' as r')
            ->select($this->relatedSelect($rc, 'r'))
            ->whereIn('r.id', function ($sub) use ($rc, $idColumn, $typeColumn, $type) {
                $sub->select($idColumn)
                    ->from($rc->owner['table'])
                    ->where('id', $rc->ownerId)
                    ->where($typeColumn, $type);
            });

        return $q->get()->map(fn ($row) => $this->decodeRelated($rc, (array) $row))->all();
    }

    /**
     * Selected columns of related rows: the related resource schema's
     * readable columns when it resolves (same whitelist as the CRUD path),
     * otherwise every column like the Go reference. The related key and
     * label are always included - the manager addresses rows by them.
     *
     * @return list<string>
     */
    private function relatedSelect(RelationContext $rc, string $alias): array
    {
        $prefix = $alias === '' ? '' : $alias . '.';
        if ($rc->related === null) {
            return [$prefix . '*'];
        }
        $cols = QueryBuilder::selectColumns($rc->related);
        foreach ([$this->relatedKey($rc->manager), $this->relatedLabel($rc->manager)] as $col) {
            if (QueryBuilder::isValidIdentifier($col) && ! in_array($col, $cols, true)) {
                $cols[] = $col;
            }
        }

        return array_map(fn ($col) => $prefix . $col, $cols);
    }

    /** @param array<string,mixed> $row @return array<string,mixed> */
    private function decodeRelated(RelationContext $rc, array $row): array
    {
        return $rc->related === null ? $row : QueryBuilder::decodeRecord($rc->related, $row);
    }

    /**
     * Move `__pivot_*` aliases into a `_pivot` object; pivot values of
     * structured fields are JSON-decoded like record columns.
     *
     * @param list<array<string,mixed>> $records
     * @param list<array<string,mixed>> $fields
     * @return list<array<string,mixed>>
     */
    private function shapePivot(array $records, array $fields): array
    {
        if ($fields === []) {
            return $records;
        }
        foreach ($records as $i => $record) {
            $pivot = [];
            foreach ($fields as $field) {
                $name = (string) ($field['name'] ?? '');
                if (! QueryBuilder::isValidIdentifier($name)) {
                    continue;
                }
                $key = '__pivot_' . $name;
                if (! array_key_exists($key, $record)) {
                    continue;
                }
                $value = $record[$key];
                if (self::fieldStoresJson($field)) {
                    $value = self::decodeJson($value);
                }
                $pivot[$name] = $value;
                unset($records[$i][$key]);
            }
            if ($pivot !== []) {
                $records[$i]['_pivot'] = $pivot;
            }
        }

        return array_values($records);
    }

    /**
     * Canonical ids of a row the owner addresses: the row `id` (relation UI)
     * or the related-key value stored in the pivot (sync/attach clients).
     *
     * @return array{id:string,pivot:string} related row id and pivot value
     */
    private function resolveOwnedRelated(RelationContext $rc, string $relatedId): array
    {
        $m = $rc->manager;
        $kind = (string) $m['kind'];

        if (in_array($kind, self::OWNER_KINDS, true)) {
            $q = DB::table($m['relatedTable'])->where('id', $relatedId)->where($m['foreignKey'], $rc->ownerId);
            if ($kind === 'morphMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
                $q->where($m['morphName'] . '_type', $this->ownerMorphType($rc));
            }
            if (! $q->exists()) {
                throw new \InvalidArgumentException('related row does not belong to this owner');
            }

            return ['id' => $relatedId, 'pivot' => $relatedId];
        }

        if (in_array($kind, self::PIVOT_KINDS, true)) {
            // Ownership must not be paged: the addressed row can be anywhere.
            $rc->allRows = true;
            $key = $this->relatedKey($m);
            foreach ($this->related($rc) as $row) {
                $rowId = self::stringValue($row['id'] ?? null);
                $pivotValue = self::stringValue($row[$key] ?? null);
                if (($rowId !== '' && $rowId === $relatedId) || ($pivotValue !== '' && $pivotValue === $relatedId)) {
                    return [
                        'id' => $rowId !== '' ? $rowId : $relatedId,
                        'pivot' => $pivotValue !== '' ? $pivotValue : $relatedId,
                    ];
                }
            }
            throw new \InvalidArgumentException('related row is not attached to this owner');
        }

        if ($kind === 'belongsTo') {
            $fk = DB::table($rc->owner['table'])->where('id', $rc->ownerId)->value($m['foreignKey']);
            if (self::stringValue($fk) !== $relatedId) {
                throw new \InvalidArgumentException('related row does not belong to this owner');
            }

            return ['id' => $relatedId, 'pivot' => $relatedId];
        }
        if ($kind === 'morphTo') {
            [$typeColumn, $type] = $this->morphToType($rc);
            $idColumn = $this->morphToIdColumn($m);
            $row = DB::table($rc->owner['table'])->where('id', $rc->ownerId)->first([$idColumn, $typeColumn]);
            $row = (array) ($row ?? []);
            if (self::stringValue($row[$idColumn] ?? null) !== $relatedId || self::stringValue($row[$typeColumn] ?? null) !== $type) {
                throw new \InvalidArgumentException('related row does not belong to this owner');
            }

            return ['id' => $relatedId, 'pivot' => $relatedId];
        }

        throw new \InvalidArgumentException('relation kind ' . $kind . ': not implemented');
    }

    /** Owner predicates for child rows: FK plus morph type. */
    private function scopeToOwner(Builder $q, RelationContext $rc): void
    {
        $m = $rc->manager;
        if (! in_array($m['kind'], self::OWNER_KINDS, true)) {
            return;
        }
        $q->where($m['foreignKey'], $rc->ownerId);
        if ($m['kind'] === 'morphMany' && QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            $q->where($m['morphName'] . '_type', $this->ownerMorphType($rc));
        }
    }

    /** @return array<string,true> */
    private function relatedSafeColumns(RelationContext $rc): array
    {
        if ($rc->related !== null) {
            return QueryBuilder::safeColumns($rc->related);
        }
        $m = $rc->manager;
        $out = [];
        $add = function (mixed $name) use (&$out) {
            if (is_string($name) && QueryBuilder::isValidIdentifier($name)) {
                $out[$name] = true;
            }
        };
        $add($m['labelField'] ?? '');
        if ($m['kind'] !== 'morphTo') {
            // For morphTo the FK and morph type live on the owner, not on the
            // related table, so they are not related payload columns.
            $add($m['foreignKey'] ?? '');
            $add(($m['morphName'] ?? '') !== '' ? $m['morphName'] . '_type' : '');
        }

        return $out;
    }

    /** @param array<string,mixed> $data @return array<string,mixed> */
    private function safePayload(RelationContext $rc, array $data): array
    {
        $safe = $this->relatedSafeColumns($rc);
        $out = [];
        foreach ($data as $key => $value) {
            if (is_string($key) && isset($safe[$key])) {
                $out[$key] = $value;
            }
        }

        return $out;
    }

    /** Fail cleanly on malformed relation metadata before it reaches SQL. */
    private function validate(RelationContext $rc): void
    {
        $m = $rc->manager;
        $kind = is_string($m['kind'] ?? null) ? $m['kind'] : '';
        if (! QueryBuilder::isValidIdentifier($m['relatedTable'] ?? null)) {
            throw new \InvalidArgumentException('relation: invalid relatedTable');
        }
        if (in_array($kind, self::PIVOT_KINDS, true)) {
            foreach (['pivotTable', 'pivotForeignKey', 'pivotRelatedKey'] as $key) {
                if (! QueryBuilder::isValidIdentifier($m[$key] ?? null)) {
                    throw new \InvalidArgumentException('relation: invalid pivot identifiers');
                }
            }
        } elseif ($kind === 'morphTo') {
            if (! QueryBuilder::isValidIdentifier($m['morphName'] ?? null)
                || ! QueryBuilder::isValidIdentifier($this->morphToIdColumn($m))
                || ! QueryBuilder::isValidIdentifier($rc->owner['table'] ?? null)) {
                throw new \InvalidArgumentException('relation: invalid morphTo identifiers (morphName is required)');
            }
        } elseif (! QueryBuilder::isValidIdentifier($m['foreignKey'] ?? null)) {
            throw new \InvalidArgumentException('relation: invalid foreignKey');
        }
        if (in_array($kind, self::MORPH_KINDS, true) && ! QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            throw new \InvalidArgumentException('relation: invalid morphName');
        }
    }

    /** @param array<string,mixed> $m */
    private function relatedKey(array $m): string
    {
        $field = $m['valueField'] ?? null;

        return is_string($field) && QueryBuilder::isValidIdentifier($field) ? $field : 'id';
    }

    /** @param array<string,mixed> $m */
    private function relatedLabel(array $m): string
    {
        $field = $m['labelField'] ?? null;

        return is_string($field) && QueryBuilder::isValidIdentifier($field) ? $field : 'name';
    }

    /**
     * Pivot fields as a list: the canonical YAML form is a sequence, a map
     * keyed by column name is accepted too (the key becomes `name`).
     *
     * @param array<string,mixed> $m
     * @return list<array<string,mixed>>
     */
    private function pivotFields(array $m): array
    {
        $fields = $m['pivotFields'] ?? null;
        if (! is_array($fields)) {
            return [];
        }
        if (array_is_list($fields)) {
            return array_values(array_filter($fields, 'is_array'));
        }
        $out = [];
        foreach ($fields as $name => $field) {
            if (! is_array($field)) {
                $field = [];
            }
            $field['name'] = $field['name'] ?? $name;
            $out[] = $field;
        }

        return $out;
    }

    /** Value stored as JSON text (array/object), mirroring Go's fieldStoresJSON. */
    private static function fieldStoresJson(array $field): bool
    {
        $type = (string) ($field['type'] ?? 'text');
        if (in_array($type, ['repeater', 'nestedform', 'taglist', 'checkboxlist', 'balloon-selector'], true)) {
            return true;
        }
        if ($type === 'fileupload') {
            return strtolower((string) ($field['mode'] ?? '')) === 'multiple';
        }
        if ($type === 'relation') {
            return ($field['multiple'] ?? false) === true;
        }

        return false;
    }

    /** Encode structured bindings (arrays/objects) as JSON text. */
    private static function encodeValue(mixed $value): mixed
    {
        if (! is_array($value)) {
            return $value;
        }
        $json = json_encode($value);

        return $json === false ? $value : $json;
    }

    /** Decode stored JSON text; non-strings, empty and invalid JSON stay as stored. */
    private static function decodeJson(mixed $value): mixed
    {
        if (! is_string($value) || $value === '') {
            return $value;
        }
        $decoded = json_decode($value, true);

        return json_last_error() === JSON_ERROR_NONE ? $decoded : $value;
    }

    private static function escapeLike(string $value): string
    {
        return (string) preg_replace('/[!%_]/', '!$0', $value);
    }

    /** Raw-column text cast so LIKE also works on numeric keys. */
    private function textCast(string $column): string
    {
        $connection = DB::connection();
        $wrapped = $connection->getQueryGrammar()->wrap($column);

        return $connection->getDriverName() === 'mysql'
            ? 'CAST(' . $wrapped . ' AS CHAR)'
            : 'CAST(' . $wrapped . ' AS TEXT)';
    }

    private function morphToIdColumn(array $m): string
    {
        if (QueryBuilder::isValidIdentifier($m['foreignKey'] ?? null)) {
            return $m['foreignKey'];
        }
        if (QueryBuilder::isValidIdentifier($m['morphName'] ?? null)) {
            return $m['morphName'] . '_id';
        }

        return '';
    }

    private function morphToTypeColumn(array $m): string
    {
        return QueryBuilder::isValidIdentifier($m['morphName'] ?? null) ? $m['morphName'] . '_type' : '';
    }

    /** @return array{0:string,1:string} type column and stored value */
    private function morphToType(RelationContext $rc): array
    {
        $m = $rc->manager;
        $column = $this->morphToTypeColumn($m);
        if ($column === '') {
            throw new \InvalidArgumentException('morphTo: morphName is required to address the type column');
        }
        $type = $rc->related['modelClass'] ?? $m['model'] ?? '';
        if (! is_string($type) || $type === '') {
            throw new \InvalidArgumentException('morphTo: unknown morph type: set relationManager.model or the related resource modelClass');
        }

        return [$column, $type];
    }

    /** Value stored in `<morphName>_type` for rows owned by this resource. */
    private function ownerMorphType(RelationContext $rc): string
    {
        $type = $rc->owner['modelClass'] ?? $rc->owner['resource'] ?? '';
        if (! is_string($type) || $type === '') {
            throw new \InvalidArgumentException('relation: unknown owner morph type');
        }

        return $type;
    }

    private static function stringValue(mixed $value): string
    {
        return is_scalar($value) ? (string) $value : '';
    }
}
