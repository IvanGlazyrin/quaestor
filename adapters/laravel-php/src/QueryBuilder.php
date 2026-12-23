<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Support\Facades\DB;

/** Whitelisted, parameterized query construction. No raw HTTP into SQL. */
class QueryBuilder
{
    /** Upper bound for one list page (mirrors the Go adapter's maxPerPage). */
    public const MAX_PER_PAGE = 500;

    /**
     * Upper bound for the page number. (page - 1) * MAX_PER_PAGE must stay a
     * PHP int: an unbounded page overflows the OFFSET binding to a float and
     * the SQL driver errors.
     */
    public const MAX_PAGE = 1_000_000;

    /**
     * Form widget types that render UI without a backing table column:
     * layout (section/partial), static content (hint/html/markup), actions
     * (button), file attachments (attach/attachOne/attachMany) and media.
     * Selecting or writing them would put an unknown identifier into SQL.
     * A relation is handled separately (fieldColumn): it is a column only
     * when it names one.
     */
    private const NON_COLUMN_FORM_WIDGETS = [
        'section', 'partial', 'hint', 'html', 'markup', 'button', 'attach', 'attachOne', 'attachMany', 'media',
    ];

    /**
     * List column types that are not a plain table column by default: a
     * partial renders a template and may have no backing column. html and
     * custom are render hints over a value (docs-site/list.md "Column
     * types"), so they stay columns; `column: false` excludes any entry.
     */
    private const NON_COLUMN_LIST_TYPES = ['partial'];

    /**
     * Widget types whose value is a secret or a transport token (password
     * inputs, hidden inputs like CSRF/remember tokens): never read back.
     */
    private const NEVER_READ_WIDGETS = ['password', 'hidden'];

    public static function isValidIdentifier(string $s): bool
    {
        return (bool) preg_match('/^[A-Za-z_][A-Za-z0-9_]*$/', $s);
    }

    /**
     * A query-string value as a scalar, or null when the request sent an
     * array/object where a scalar belongs (Request::query can return arrays).
     */
    private static function scalar(mixed $value): mixed
    {
        return is_string($value) || is_int($value) || is_float($value) ? $value : null;
    }

    /** Strict integer from an untrusted scalar; $default for arrays/garbage. */
    private static function intValue(mixed $value, int $default): int
    {
        $value = self::scalar($value);
        if ($value === null || $value === '' || ! is_numeric($value)) {
            return $default;
        }
        return (int) $value;
    }

    /**
     * Normalize raw HTTP query params into the safe list query. Every value is
     * cast to the expected scalar type, filters are whitelisted, perPage is
     * capped at MAX_PER_PAGE and page is clamped to [1, MAX_PAGE] (mirrors Go
     * ParseListQuery).
     *
     * @param array<string,mixed> $raw Request::query()
     * @return array{page:int,perPage:int,sort:?string,dir:?string,search:string,filters:array<string,string>}
     */
    public static function parseListQuery(array $res, array $raw): array
    {
        $list = is_array($res['list'] ?? null) ? $res['list'] : [];

        $page = self::intValue($raw['page'] ?? null, 0);
        $page = max(1, min(self::MAX_PAGE, $page));

        $defaultPerPage = self::intValue($list['perPage'] ?? null, 15);
        $defaultPerPage = max(1, min(self::MAX_PER_PAGE, $defaultPerPage));
        $perPage = self::intValue($raw['perPage'] ?? null, 0);
        $perPage = $perPage > 0 ? $perPage : $defaultPerPage;
        $perPage = max(1, min(self::MAX_PER_PAGE, $perPage));

        $defaultSort = is_array($list['defaultSort'] ?? null) ? $list['defaultSort'] : [];
        $sort = self::scalar($raw['sort'] ?? null);
        $sort = is_string($sort) && $sort !== '' ? $sort : (is_string($defaultSort['field'] ?? null) ? $defaultSort['field'] : null);

        $dir = self::scalar($raw['dir'] ?? null);
        $dir = in_array($dir, ['asc', 'desc'], true) ? $dir : (in_array($defaultSort['dir'] ?? null, ['asc', 'desc'], true) ? $defaultSort['dir'] : 'asc');

        $search = self::scalar($raw['search'] ?? null);
        $search = is_string($search) ? $search : (is_int($search) || is_float($search) ? (string) $search : '');

        $allowed = array_column(is_array($list['filters'] ?? null) ? $list['filters'] : [], 'name');
        $filters = [];
        foreach (is_array($raw['filters'] ?? null) ? $raw['filters'] : [] as $name => $value) {
            if (! is_string($name) || ! in_array($name, $allowed, true)) {
                continue;
            }
            // `filters[name][]=x` arrives as an array: take the first scalar,
            // like the Go adapter's vals[0].
            while (is_array($value)) {
                $first = null;
                foreach ($value as $item) {
                    if (is_scalar($item)) {
                        $first = $item;
                        break;
                    }
                }
                $value = $first;
            }
            if (! is_scalar($value) || $value === '') {
                continue;
            }
            $filters[$name] = is_bool($value) ? ($value ? '1' : '0') : (string) $value;
        }

        return ['page' => $page, 'perPage' => $perPage, 'sort' => $sort, 'dir' => $dir, 'search' => $search, 'filters' => $filters];
    }

    /**
     * Columns a read may return: the identity column, the list columns that
     * are real columns and every readable top-level form field. A table
     * column the schema does not describe (password, remember_token,
     * api_token, ...) is never selected, so it cannot leak into the Inertia
     * props - Eloquent's `$hidden` does not apply to query-builder rows.
     *
     * Dotted names (relations), non-data widgets (section/partial/hint/html/
     * markup/button/attach/media), relation names, multiple relations,
     * password and hidden fields, partial list columns, explicitly excluded
     * columns (`column: false`) and invalid identifiers are skipped.
     *
     * @return list<string>
     */
    public static function selectColumns(array $res): array
    {
        $cols = ['id' => true];
        foreach ($res['list']['columns'] ?? [] as $column) {
            $name = is_array($column) ? ($column['name'] ?? null) : $column;
            if (! is_string($name) || ! self::isValidIdentifier($name)) continue;
            if (! self::isColumnListEntry($column)) continue;
            $cols[$name] = true;
        }
        foreach (self::flattenFields($res['form'] ?? null) as $name => $field) {
            $name = (string) $name;
            if (! self::isReadableField($name, $field)) continue;
            $cols[$name] = true;
        }
        return array_keys($cols);
    }

    /**
     * Is a list column entry backed by a plain table column? A partial renders
     * a template, a relation entry is a column only when it names the FK
     * column (`project_id`, not `project`), secrets are never read, and
     * `column: false` excludes any entry.
     */
    public static function isColumnListEntry(mixed $column): bool
    {
        if (! is_array($column)) return true; // scalar shorthand: a name only
        if (($column['column'] ?? null) === false) return false;
        $type = (string) ($column['type'] ?? '');
        if (in_array($type, self::NEVER_READ_WIDGETS, true)) return false;
        if ($type === 'relation') {
            $name = $column['name'] ?? null;
            return is_string($name) && str_ends_with($name, '_id');
        }
        return ! in_array($type, self::NON_COLUMN_LIST_TYPES, true);
    }

    /**
     * The table column a form field is stored in, or null when it has none.
     *
     * A relation field is the FK column only when its name is that column
     * (`<name>_id`, as in `project_id: { type: relation }`); a field named
     * after the relation (`author`) or a multiple relation has no single
     * column and is neither read nor written by this adapter.
     */
    public static function fieldColumn(string $name, mixed $field): ?string
    {
        if (! self::isValidIdentifier($name)) return null; // dotted relation paths too
        if (! is_array($field)) return $name; // scalar shorthand, e.g. `title: text`
        $type = (string) ($field['type'] ?? 'text');
        if (in_array($type, self::NON_COLUMN_FORM_WIDGETS, true)) return null;
        if ($type === 'relation') {
            $multiple = (bool) ($field['multiple'] ?? false);
            return ! $multiple && str_ends_with($name, '_id') ? $name : null;
        }
        return $name;
    }

    /**
     * Can a form field's value be read back into the form? It needs a column
     * (fieldColumn), and password inputs and hidden fields/inputs are never
     * prefilled.
     */
    public static function isReadableField(string $name, mixed $field): bool
    {
        if (self::fieldColumn($name, $field) === null) return false;
        if (! is_array($field)) return true;
        if (in_array((string) ($field['type'] ?? 'text'), self::NEVER_READ_WIDGETS, true)) return false;
        return ($field['hidden'] ?? false) !== true;
    }

    /**
     * The list query as Laravel query builders: `rows` for the page (sort,
     * limit and offset applied) and `count` for the total (filters only).
     * The driver grammar quotes identifiers (MySQL backticks, Postgres and
     * SQLite double quotes), so nothing is quoted by hand; values are always
     * bindings. Table, selected columns, searchable/filter/sort names are
     * whitelisted.
     *
     * @param array $res normalized resource schema
     * @param array $q ['page','perPage','sort','dir','search','filters']
     * @param int $maxPerPage cap for perPage; the list page uses MAX_PER_PAGE,
     *                        CSV export passes its own (higher) row cap
     * @return array{rows:object,count:object}
     */
    public static function select(array $res, array $q, int $maxPerPage = self::MAX_PER_PAGE): array
    {
        $table = $res['table'] ?? '';
        if (! is_string($table) || ! self::isValidIdentifier($table)) {
            throw new \InvalidArgumentException('Invalid table identifier.');
        }

        $query = DB::table($table)->select(self::selectColumns($res));

        // Searchable columns: the declared list plus list columns marked
        // searchable. Dotted names are relations, not columns, and every name
        // must be a plain identifier backed by a real column (a searchable
        // partial/relation entry would be the same "Unknown column" error as
        // selecting it).
        $columnSearchable = [];
        foreach ($res['list']['columns'] ?? [] as $c) {
            $name = is_array($c) ? ($c['name'] ?? null) : $c;
            if (is_string($name) && ! str_contains($name, '.') && ($c['searchable'] ?? false) && self::isColumnListEntry($c)) {
                $columnSearchable[] = $name;
            }
        }
        $searchable = array_values(array_unique(array_filter(
            array_merge((array) ($res['list']['searchable'] ?? []), $columnSearchable),
            fn ($s) => is_string($s) && self::isValidIdentifier($s)
        )));

        // Untrusted values: scalar() drops arrays before they reach the query
        // builder (direct callers may bypass parseListQuery).
        $search = trim((string) (self::scalar($q['search'] ?? null) ?? ''));
        if ($search !== '' && $searchable !== []) {
            $query->where(function ($nested) use ($searchable, $search) {
                foreach ($searchable as $i => $field) {
                    if ($i === 0) {
                        $nested->where($field, 'like', '%' . $search . '%');
                    } else {
                        $nested->orWhere($field, 'like', '%' . $search . '%');
                    }
                }
            });
        }

        $allowedFilters = [];
        foreach ($res['list']['filters'] ?? [] as $f) {
            if (is_array($f) && isset($f['name'])) $allowedFilters[$f['name']] = $f;
        }

        foreach (is_array($q['filters'] ?? null) ? $q['filters'] : [] as $name => $value) {
            if (! is_string($name) || ! isset($allowedFilters[$name]) || ! self::isValidIdentifier($name)) continue;
            $value = is_bool($value) ? ($value ? '1' : '0') : self::scalar($value);
            if ($value === null || $value === '') continue;
            $type = $allowedFilters[$name]['type'] ?? '';
            if ($type === 'checkbox' || $type === 'switch') {
                $query->where($name, '=', filter_var($value, FILTER_VALIDATE_BOOLEAN));
            } elseif ($type === 'text') {
                $query->where($name, 'like', '%' . $value . '%');
            } else {
                $query->where($name, '=', $value);
            }
        }

        // The total shares the filters but not the ordering or the page window.
        $count = clone $query;

        // Order by a whitelisted sortable column, else the schema default.
        $sort = self::scalar($q['sort'] ?? null);
        $sort = is_string($sort) ? $sort : '';
        if ($sort !== '' && self::isValidIdentifier($sort) && self::isSortable($res, $sort)) {
            $dir = strtolower((string) (self::scalar($q['dir'] ?? null) ?? 'asc')) === 'desc' ? 'desc' : 'asc';
            $query->orderBy($sort, $dir);
        } else {
            $defaultSort = $res['list']['defaultSort']['field'] ?? null;
            if (is_string($defaultSort) && self::isValidIdentifier($defaultSort) && self::isSortable($res, $defaultSort)) {
                $defaultDir = strtolower((string) ($res['list']['defaultSort']['dir'] ?? 'asc')) === 'desc' ? 'desc' : 'asc';
                $query->orderBy($defaultSort, $defaultDir);
            }
        }

        $perPage = max(1, min($maxPerPage, self::intValue($q['perPage'] ?? null, 15)));
        // Capped page: the offset stays an int even for out-of-range input.
        $page = max(1, min(self::MAX_PAGE, self::intValue($q['page'] ?? null, 1)));
        $query->offset(($page - 1) * $perPage)->limit($perPage);

        return ['rows' => $query, 'count' => $count];
    }

    public static function isSortable(array $res, string $field): bool
    {
        if ($field === 'id') return true;
        foreach ($res['list']['columns'] ?? [] as $c) {
            if (($c['name'] ?? null) === $field && ($c['sortable'] ?? false)) return true;
        }
        return false;
    }

    /**
     * Whitelisted insert/update keys from schema form fields: the column of
     * every data field (readable or not). Whether a value is actually written
     * is decided by writeValues()/isWritableValue(): a never-read field only
     * accepts a deliberate non-empty value.
     *
     * @return array<string,true>
     */
    public static function safeColumns(array $res): array
    {
        $cols = [];
        foreach (self::flattenFields($res['form'] ?? null) as $name => $field) {
            $name = (string) $name;
            if (self::fieldColumn($name, $field) === null || ! self::isDataField($field)) continue;
            $cols[$name] = true;
        }
        return $cols;
    }

    /**
     * Values from the request that may be persisted: keys whitelisted by
     * safeColumns(), empty widget defaults of never-read fields dropped, and
     * arrays JSON-encoded.
     *
     * The form UI builds a default for every field ("" for text-like widgets,
     * [] for repeaters), so an untouched password / hidden / relation input is
     * submitted empty. Writing it would erase the stored secret or FK that
     * edit() deliberately never sends into the form.
     *
     * @param array<string,mixed> $data
     * @return array<string,mixed>
     */
    public static function writeValues(array $res, array $data): array
    {
        $fields = self::flattenFields($res['form'] ?? null);
        $cols = self::safeColumns($res);
        $out = [];
        foreach ($data as $name => $value) {
            if (! is_string($name) || ! isset($cols[$name])) continue;
            if (! self::isWritableValue($name, $fields[$name] ?? null, $value)) continue;
            $out[$name] = $value;
        }
        return self::encodeValues($out);
    }

    /**
     * Is a submitted value a deliberate write? A non-empty value always is.
     * An empty one ("", null) of a field the form cannot read back is the
     * untouched widget default, not an edit - the stored value was never
     * shown, so it cannot be replaced. A relation submits "" when nothing is
     * selected; null explicitly clears the FK. A readable column keeps ""
     * (clearing a text column is a real edit).
     */
    public static function isWritableValue(string $name, mixed $field, mixed $value): bool
    {
        if ($value !== '' && $value !== null) return true;
        if (! self::isReadableField($name, $field)) return false;
        if (is_array($field) && ($field['type'] ?? 'text') === 'relation') return $value === null;
        return true;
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

    /**
     * Columns the UI renders as structured widgets: their DB value is JSON
     * text, so writes must encode and reads decode it. Besides repeater and
     * nested form this covers array-valued widgets (taglist, checkboxlist /
     * balloon-selector, multiple fileupload): the UI hands them string[] and
     * encodeValues() JSON-encodes any array. A relation stays out: a single
     * one is a scalar id and a multiple one has no single column.
     *
     * @return array<string,true>
     */
    public static function jsonColumns(array $res): array
    {
        $cols = [];
        foreach (self::flattenFields($res['form'] ?? null) as $name => $field) {
            if (! is_array($field)) continue;
            $type = $field['type'] ?? '';
            if (in_array($type, ['repeater', 'nestedform', 'taglist', 'checkboxlist', 'balloon-selector'], true)) {
                $cols[$name] = true;
            } elseif ($type === 'fileupload' && strtolower((string) ($field['mode'] ?? '')) === 'multiple') {
                $cols[$name] = true;
            }
        }
        foreach ($res['list']['columns'] ?? [] as $c) {
            if (! is_array($c)) continue;
            if (! in_array($c['type'] ?? '', ['repeater', 'taglist', 'checkboxlist', 'balloon-selector'], true)) continue;
            $name = $c['name'] ?? null;
            if (is_string($name) && $name !== '' && ! str_contains($name, '.')) $cols[$name] = true;
        }
        return $cols;
    }

    /**
     * JSON-encode array bindings for insert/update: a repeater/nested-form
     * value arrives as an array, which the SQL driver cannot bind. Scalars
     * (string, number, bool, null) are kept as-is.
     *
     * @param array<string,mixed> $values
     * @return array<string,mixed>
     */
    public static function encodeValues(array $values): array
    {
        $out = [];
        foreach ($values as $key => $value) {
            if (is_array($value)) {
                $json = json_encode($value);
                $out[$key] = $json === false ? $value : $json;
                continue;
            }
            $out[$key] = $value;
        }
        return $out;
    }

    /**
     * Decode JSON text back into arrays/objects for the widgets that render
     * structured values (repeater/nested form). Plain columns are untouched
     * and invalid JSON stays as stored.
     *
     * @param array<string,mixed> $record
     * @return array<string,mixed>
     */
    public static function decodeRecord(array $res, array $record): array
    {
        foreach (array_keys(self::jsonColumns($res)) as $col) {
            if (! array_key_exists($col, $record)) continue;
            $value = $record[$col];
            if (! is_string($value) || $value === '') continue;
            $decoded = json_decode($value, true);
            if (json_last_error() === JSON_ERROR_NONE) $record[$col] = $decoded;
        }
        return $record;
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
