<?php

namespace Quaestor\LaravelPhp;

/** Whitelisted, parameterized query construction. No raw HTTP into SQL. */
class QueryBuilder
{
    public static function isValidIdentifier(string $s): bool
    {
        return (bool) preg_match('/^[A-Za-z_][A-Za-z0-9_]*$/', $s);
    }

    private static function quote(string $ident): string
    {
        // MySQL/Postgres both accept double quotes; validated identifier
        return '"' . $ident . '"';
    }

    /** @param array $res @param array $q ['page','perPage','sort','dir','search','filters'] */
    public static function select(array $res, array $q): array
    {
        $table = self::quote($res['table']);
        $where = [];
        $bindings = [];

        $searchable = array_values(array_filter(array_merge(
            $res['list']['searchable'] ?? [],
            array_column(array_filter($res['list']['columns'] ?? [], fn ($c) => ($c['searchable'] ?? false) && !str_contains($c['name'], '.')), 'name')
        ), fn ($s) => self::isValidIdentifier($s)));

        $search = trim((string) ($q['search'] ?? ''));
        if ($search !== '' && $searchable) {
            $ors = [];
            foreach ($searchable as $f) {
                $ors[] = $table . '.' . self::quote($f) . ' LIKE ?';
                $bindings[] = '%' . $search . '%';
            }
            $where[] = '(' . implode(' OR ', $ors) . ')';
        }

        $allowedFilters = [];
        foreach ($res['list']['filters'] ?? [] as $f) $allowedFilters[$f['name']] = $f;

        foreach (($q['filters'] ?? []) as $name => $value) {
            if (!isset($allowedFilters[$name]) || !self::isValidIdentifier($name) || $value === null || $value === '') continue;
            $f = $allowedFilters[$name];
            $col = $table . '.' . self::quote($name);
            if (($f['type'] ?? '') === 'checkbox' || ($f['type'] ?? '') === 'switch') {
                $where[] = "$col = ?"; $bindings[] = filter_var($value, FILTER_VALIDATE_BOOLEAN);
            } elseif (($f['type'] ?? '') === 'text') {
                $where[] = "$col LIKE ?"; $bindings[] = '%' . $value . '%';
            } else {
                $where[] = "$col = ?"; $bindings[] = $value;
            }
        }

        $whereSql = $where ? ' WHERE ' . implode(' AND ', $where) : '';

        // order by whitelisted sortable
        $orderSql = '';
        $sort = (string) ($q['sort'] ?? '');
        if ($sort !== '' && self::isValidIdentifier($sort) && self::isSortable($res, $sort)) {
            $dir = strtolower((string) ($q['dir'] ?? 'asc')) === 'desc' ? 'DESC' : 'ASC';
            $orderSql = ' ORDER BY ' . $table . '.' . self::quote($sort) . " $dir";
        } elseif (($res['list']['defaultSort']['field'] ?? null) && self::isValidIdentifier($res['list']['defaultSort']['field']) && self::isSortable($res, $res['list']['defaultSort']['field'])) {
            $dir = strtolower($res['list']['defaultSort']['dir'] ?? 'asc') === 'desc' ? 'DESC' : 'ASC';
            $orderSql = ' ORDER BY ' . $table . '.' . self::quote($res['list']['defaultSort']['field']) . " $dir";
        }

        $perPage = max(1, (int) ($q['perPage'] ?? 15));
        $page = max(1, (int) ($q['page'] ?? 1));
        $offset = ($page - 1) * $perPage;

        $sql = "SELECT $table.* FROM $table$whereSql$orderSql LIMIT ? OFFSET ?";
        $countSql = "SELECT COUNT(*) FROM $table$whereSql";

        return [
            'sql' => $sql,
            'countSql' => $countSql,
            'bindings' => array_merge($bindings, [$perPage, $offset]),
            'countBindings' => $bindings,
        ];
    }

    public static function isSortable(array $res, string $field): bool
    {
        if ($field === 'id') return true;
        foreach ($res['list']['columns'] ?? [] as $c) {
            if (($c['name'] ?? null) === $field && ($c['sortable'] ?? false)) return true;
        }
        return false;
    }

    /** whitelisted insert/update columns from schema form fields */
    public static function safeColumns(array $res): array
    {
        $cols = [];
        foreach (self::flattenFields($res['form'] ?? null) as $name => $field) {
            if (!self::isDataField($field) || !self::isValidIdentifier($name) || str_contains($name, '.')) continue;
            $cols[$name] = true;
        }
        return $cols;
    }

    /**
     * Mirrors the Go adapter's isDataField: read-only/disabled fields and
     * non-data widgets (section/partial) are never written from request data.
     */
    public static function isDataField(mixed $field): bool
    {
        if (!is_array($field)) return true; // scalar shorthand, e.g. `title: text`
        if (($field['readonly'] ?? false) || ($field['readOnly'] ?? false) || ($field['disabled'] ?? false)) {
            return false;
        }
        return !in_array($field['type'] ?? 'text', ['section', 'partial'], true);
    }

    /** @return array<string,array> */
    public static function flattenFields(?array $form): array
    {
        $out = [];
        if (!$form) return $out;
        foreach ($form['fields'] ?? [] as $k => $v) $out[$k] = $v;
        foreach ($form['tabs'] ?? [] as $tab) foreach ($tab as $k => $v) $out[$k] = $v;
        foreach ($form['secondaryTabs'] ?? [] as $tab) foreach ($tab as $k => $v) $out[$k] = $v;
        return $out;
    }
}
