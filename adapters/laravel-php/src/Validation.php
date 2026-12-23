<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Support\Facades\DB;

/**
 * Minimal Laravel-style `rules` validation server-side.
 *
 * Mirrors packages/ui/src/lib/rules.ts and adapters/laravel-go/validation.go:
 * the guaranteed common subset and its semantics are documented in
 * spec/rule-vectors.md and asserted from spec/rule-vectors.json in all stacks.
 *
 * `unique` and `exists` are server-only: they query the database and are
 * no-ops in the client engines. Callers pass the save mode and the current
 * record id so `unique` can exclude the record being updated:
 * `Validation::validate($form, $data, 'update', $id)`. The database rules also
 * run on `nestedform`/`repeater` children, where each child row's own id is
 * the except id of its `unique`.
 */
class Validation
{
    /** @return array<string,array<int,string>> */
    public static function validate(?array $form, array $data, ?string $mode = null, mixed $currentId = null): array
    {
        $errors = [];
        foreach (QueryBuilder::flattenFields($form) as $name => $schema) {
            if (($schema['readonly'] ?? false) || ($schema['readOnly'] ?? false) || ($schema['hidden'] ?? false)) continue;
            $value = $data[$name] ?? null;
            $label = $schema['label'] ?? ucfirst(str_replace('_', ' ', $name));
            $rules = (string) ($schema['rules'] ?? '');
            if (($schema['required'] ?? false) && !self::hasRule($rules, 'required')) {
                $rules = $rules === '' ? 'required' : 'required|' . $rules;
            }
            foreach (self::parseRules($rules) as $rule) {
                // Database-backed rules: optional empty values pass like every
                // other non-required rule; a query failure throws (500), never
                // silently accepts the value.
                if ($rule['name'] === 'unique' || $rule['name'] === 'exists') {
                    if (self::isEmpty($value)) continue;
                    $except = $mode === 'update' ? $currentId : null;
                    if ($msg = self::checkDatabaseRule($value, $rule, $label, $name, $except)) {
                        $errors[$name][] = $msg;
                    }
                    continue;
                }
                if ($msg = self::check($value, array_key_exists($name, $data), $rule, $label)) {
                    $errors[$name][] = $msg;
                }
            }
            self::validateNested($name, $schema, $value, $errors);
        }
        return $errors;
    }

    /**
     * Evaluates the database-backed rules of `nestedform`/`repeater` children.
     *
     * A child row is a record of its own: `unique` without an explicit except
     * id ignores the row's own id (read from `id`, or a widget's
     * `props.itemKey`), never the parent's, so re-saving an unchanged child is
     * not a false duplicate. A row without an id excludes nothing. `exists`
     * ignores the except id entirely.
     *
     * @param array<string,mixed> $schema
     * @param array<string,array<int,string>> $errors
     */
    private static function validateNested(string $name, array $schema, mixed $value, array &$errors): void
    {
        $type = $schema['type'] ?? '';
        if (!in_array($type, ['nestedform', 'repeater'], true)) return;
        $children = is_array($schema['form'] ?? null) ? $schema['form'] : [];
        if ($children === []) return;
        $itemKey = self::nestedItemKey($schema);
        if ($type === 'nestedform') {
            self::validateNestedRow($name, is_array($value) ? $value : [], $children, $itemKey, $errors);
            return;
        }
        if (!is_array($value)) return;
        foreach (array_values($value) as $i => $row) {
            self::validateNestedRow($name . '.' . $i, is_array($row) ? $row : [], $children, $itemKey, $errors);
        }
    }

    /**
     * @param array<string,mixed> $row
     * @param array<string,mixed> $children
     * @param array<string,array<int,string>> $errors
     */
    private static function validateNestedRow(string $prefix, array $row, array $children, string $itemKey, array &$errors): void
    {
        $rowId = self::nestedRowId($row, $itemKey);
        foreach ($children as $childName => $child) {
            if (!is_array($child)) continue;
            if (($child['readonly'] ?? false) || ($child['readOnly'] ?? false) || ($child['hidden'] ?? false)) continue;
            $childValue = $row[$childName] ?? null;
            $label = $child['label'] ?? ucfirst(str_replace('_', ' ', (string) $childName));
            foreach (self::parseRules((string) ($child['rules'] ?? '')) as $rule) {
                if ($rule['name'] !== 'unique' && $rule['name'] !== 'exists') continue;
                if (self::isEmpty($childValue)) continue;
                if ($msg = self::checkDatabaseRule($childValue, $rule, $label, (string) $childName, $rowId)) {
                    $errors[$prefix . '.' . $childName][] = $msg;
                    break; // one message per child field, like Go/Rust
                }
            }
        }
    }

    /** @param array<string,mixed> $schema */
    private static function nestedItemKey(array $schema): string
    {
        $key = $schema['props']['itemKey'] ?? null;
        return is_string($key) && trim($key) !== '' ? trim($key) : 'id';
    }

    /** @param array<string,mixed> $row */
    private static function nestedRowId(array $row, string $key): mixed
    {
        $id = $row[$key] ?? null;
        if (is_string($id)) return trim($id) === '' ? null : $id;
        if (is_int($id) || is_float($id)) return $id;
        return null;
    }

    /** @return array<int,array{name:string,params:array<int,string>}> */
    public static function parseRules(string $rules): array
    {
        $out = [];
        foreach (array_filter(array_map('trim', explode('|', $rules))) as $token) {
            if (str_contains($token, ':')) {
                [$name, $arg] = explode(':', $token, 2);
                $name = strtolower($name);
                // Quoted lists keep their commas; a regex body is one parameter.
                $params = in_array($name, ['regex', 'not_regex'], true) ? [$arg] : self::splitParams($arg);
                $out[] = ['name' => $name, 'params' => $params];
            } else {
                $out[] = ['name' => strtolower($token), 'params' => []];
            }
        }
        return $out;
    }

    private static function hasRule(string $rules, string $name): bool
    {
        foreach (self::parseRules($rules) as $rule) {
            if ($rule['name'] === $name) return true;
        }
        return false;
    }

    /** @return array<int,string> */
    private static function splitParams(string $arg): array
    {
        $out = [];
        $cur = '';
        $inQuote = false;
        $len = strlen($arg);
        for ($i = 0; $i < $len; $i++) {
            $ch = $arg[$i];
            if ($ch === '"') {
                $inQuote = !$inQuote;
                continue;
            }
            if ($ch === ',' && !$inQuote) {
                $out[] = $cur;
                $cur = '';
                continue;
            }
            $cur .= $ch;
        }
        $out[] = $cur;
        return array_map('trim', $out);
    }

    private static function check(mixed $value, bool $present, array $rule, string $label): ?string
    {
        $s = self::stringify($value);
        $name = $rule['name'];
        if ($name === 'required') {
            return (!$present || self::isEmpty($value)) ? "$label обязательно." : null;
        }
        if (in_array($name, ['nullable', 'sometimes'], true)) return null;
        if (self::isEmpty($value)) return null;

        switch ($name) {
            case 'string':
                if (!is_string($value)) return "$label должно быть строкой.";
                break;
            case 'array':
                if (!is_array($value)) return "$label должно быть массивом.";
                break;
            case 'numeric':
                if (!self::isNumericValue($value)) return "$label должно быть числом.";
                break;
            case 'integer':
                if (!self::isIntegerValue($value)) return "$label должно быть целым числом.";
                break;
            case 'boolean':
                // Laravel strict semantics: true, false, 0, 1, "0", "1";
                // JSON 1.0/0.0 arrive as floats and are integral booleans too.
                if (!self::isBool($value)) return "$label должно быть булевым.";
                break;
            case 'email':
                // D: $ matches only at the very end, like JS/RE2 (no final-newline exception).
                if (!preg_match('/^[^\s@]+@[^\s@]+\.[^\s@]+$/D', $s)) return "$label должно быть корректным email.";
                break;
            case 'url':
                if (!self::isHttpUrl($s)) return "$label должно быть корректным URL.";
                break;
            case 'date':
                if (!self::isDate($s)) return "$label должно быть корректной датой.";
                break;
            case 'max':
                $n = self::numericParam($rule['params'][0] ?? null);
                if ($n !== null && self::length($value) > $n) {
                    return "$label не должно превышать {$rule['params'][0]}.";
                }
                break;
            case 'min':
                $n = self::numericParam($rule['params'][0] ?? null);
                if ($n !== null && self::length($value) < $n) {
                    return "$label должно быть не менее {$rule['params'][0]}.";
                }
                break;
            case 'between':
                $a = self::numericParam($rule['params'][0] ?? null);
                $b = self::numericParam($rule['params'][1] ?? null);
                if ($a !== null && $b !== null) {
                    $l = self::length($value);
                    if ($l < $a || $l > $b) return "$label должно быть между $a и $b.";
                }
                break;
            case 'size':
                $n = self::numericParam($rule['params'][0] ?? null);
                if ($n !== null && self::length($value) !== $n) {
                    return "$label должно быть размером {$rule['params'][0]}.";
                }
                break;
            case 'in':
                if (!in_array($s, $rule['params'], true)) return "$label содержит недопустимое значение.";
                break;
            case 'not_in':
                if (in_array($s, $rule['params'], true)) return "$label содержит недопустимое значение.";
                break;
            case 'regex':
            case 'not_regex':
                $re = self::compileRegex($rule['params'][0] ?? '');
                if ($re === null || @preg_match($re, '') === false) break; // invalid pattern: ignore (parity with TS/Go)
                $matched = @preg_match($re, $s);
                if ($name === 'regex' && $matched !== 1) return "$label не соответствует формату.";
                if ($name === 'not_regex' && $matched === 1) return "$label не соответствует формату.";
                break;
        }
        return null;
    }

    /**
     * Evaluates the server-only rules through the Laravel query builder:
     * `unique:table,column[,exceptId]` fails when a row already holds the
     * value, `exists:table,column` fails when none does. The column defaults to
     * the field name. Identifiers are whitelisted (they may come from YAML but
     * are still untrusted for SQL), the value and except id are bindings.
     * $fallbackExcept is the id a `unique` without an explicit third parameter
     * ignores: the updated record on the top level, the child row's own id
     * inside a nested widget.
     *
     * @param array{name:string,params:array<int,string>} $rule
     */
    private static function checkDatabaseRule(mixed $value, array $rule, string $label, string $field, mixed $fallbackExcept): ?string
    {
        $table = (string) ($rule['params'][0] ?? '');
        $column = (string) ($rule['params'][1] ?? '');
        if ($column === '') $column = $field;
        if (! self::isValidIdentifier($table) || ! self::isValidIdentifier($column)) {
            throw new \InvalidArgumentException("Invalid table or column in {$rule['name']} rule: $table.$column");
        }
        $query = DB::table($table)->where($column, $value);
        if ($rule['name'] === 'unique') {
            if (count($rule['params']) > 3) {
                throw new \InvalidArgumentException('unique supports at most unique:table,column[,exceptId]');
            }
            $except = $rule['params'][2] ?? null;
            if ($except === null || $except === '' || strcasecmp((string) $except, 'NULL') === 0) {
                $except = $fallbackExcept;
            }
            if ($except !== null && $except !== '') $query = $query->where('id', '!=', $except);
            return $query->exists() ? "$label уже занято." : null;
        }
        if (count($rule['params']) > 2) {
            throw new \InvalidArgumentException('exists supports at most exists:table,column');
        }
        return $query->exists() ? null : "$label: выбранное значение не существует.";
    }

    private static function isValidIdentifier(string $s): bool
    {
        return preg_match('/^[A-Za-z_][A-Za-z0-9_]*$/D', $s) === 1;
    }

    private static function isEmpty(mixed $v): bool
    {
        return $v === null || $v === '' || $v === [] || (is_string($v) && trim($v) === '');
    }

    /** Length used by min/max/between/size: code points, items or the number. */
    private static function length(mixed $v): float
    {
        if (is_int($v) || is_float($v)) return (float) $v;
        if (is_array($v)) return (float) count($v);
        if (is_bool($v)) return $v ? 1.0 : 0.0;
        if ($v === null) return 0.0;
        return (float) self::codePoints((string) $v);
    }

    private static function codePoints(string $s): int
    {
        if (function_exists('mb_strlen')) return mb_strlen($s, 'UTF-8');
        $n = preg_match_all('/./us', $s);
        return $n === false ? strlen($s) : $n;
    }

    /** Scalar-to-string form shared with TS/Go for in/not_in and regex. */
    private static function stringify(mixed $value): string
    {
        if ($value === null) return '';
        if (is_bool($value)) return $value ? '1' : '0';
        if (is_int($value)) return (string) $value;
        if (is_float($value)) {
            if (is_nan($value) || is_infinite($value)) return (string) $value;
            if ($value == 0.0) return '0';
            if (floor($value) == $value && abs($value) <= PHP_INT_MAX) return (string) (int) $value;
            return (string) $value;
        }
        if (is_string($value)) return $value;
        $json = json_encode($value);
        return $json === false ? '' : $json;
    }

    private static function isNumericValue(mixed $value): bool
    {
        if (is_int($value)) return true;
        if (is_float($value)) return is_finite($value);
        if (is_string($value)) {
            return preg_match('/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/', trim($value)) === 1;
        }
        return false;
    }

    private static function isIntegerValue(mixed $value): bool
    {
        if (is_int($value)) return true;
        if (is_float($value)) return is_finite($value) && floor($value) == $value;
        if (is_string($value)) return preg_match('/^[+-]?\d+$/', trim($value)) === 1;
        return false;
    }

    private static function isHttpUrl(string $s): bool
    {
        $s = trim($s);
        // Internal whitespace never belongs in a URL; parse_url would keep it.
        if ($s === '' || preg_match('/[ \t\r\n\v\f]/', $s)) return false;
        $parts = parse_url($s);
        if ($parts === false || !isset($parts['scheme'], $parts['host']) || $parts['host'] === '') return false;
        if (!in_array(strtolower($parts['scheme']), ['http', 'https'], true)) return false;
        if (isset($parts['port']) && ($parts['port'] < 1 || $parts['port'] > 65535)) return false;
        return true;
    }

    private static function isBool(mixed $v): bool
    {
        if (is_bool($v)) return true;
        if (is_int($v) || is_float($v)) return $v == 0 || $v == 1;
        if (is_string($v)) return $v === '0' || $v === '1';
        return false;
    }

    /** Rule parameters use the same strict decimal grammar as `numeric`. */
    private static function numericParam(?string $param): ?float
    {
        if ($param === null) return null;
        $s = trim($param);
        if (preg_match('/^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$/', $s) !== 1) return null;
        $n = (float) $s;
        return is_finite($n) ? $n : null;
    }

    /** Canonical date subset: YYYY-MM-DD with an optional HH:MM[:SS] time. */
    private static function isDate(string $s): bool
    {
        if (!preg_match('/^(\d{4})-(\d{2})-(\d{2})(?:[T ](\d{2}):(\d{2})(?::(\d{2}))?)?$/', trim($s), $m)) return false;
        $year = (int) $m[1];
        $month = (int) $m[2];
        $day = (int) $m[3];
        $hour = isset($m[4]) && $m[4] !== '' ? (int) $m[4] : 0;
        $minute = isset($m[5]) && $m[5] !== '' ? (int) $m[5] : 0;
        $second = isset($m[6]) && $m[6] !== '' ? (int) $m[6] : 0;
        if ($month < 1 || $month > 12 || $hour > 23 || $minute > 59 || $second > 59) return false;
        $days = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
        $lastDay = $days[$month - 1];
        if ($month === 2 && (($year % 4 === 0 && $year % 100 !== 0) || $year % 400 === 0)) $lastDay = 29;
        return $day >= 1 && $day <= $lastDay;
    }

    private static function compileRegex(string $pattern): ?string
    {
        $body = $pattern;
        $flags = '';
        if ($pattern !== '' && $pattern[0] === '/') {
            $last = strrpos($pattern, '/');
            if ($last !== false && $last > 0) {
                $body = substr($pattern, 1, $last - 1);
                $flags = substr($pattern, $last + 1);
            }
        }
        if ($body === '') return null;
        $pcreFlags = '';
        foreach (str_split($flags) as $f) {
            if (in_array($f, ['i', 'm', 's'], true)) $pcreFlags .= $f;
        }
        // D: $ matches only at the very end, like JS/RE2 (no final-newline exception).
        $pcreFlags .= 'D';
        // (*UTF) gives code-point semantics without PCRE_UCP, so \d \w \s stay
        // ASCII exactly like JS RegExp and Go RE2.
        foreach (['/', '#', '~', '%', '!', '@', ';', '`'] as $d) {
            if (!str_contains($body, $d)) return $d . '(*UTF)' . $body . $d . $pcreFlags;
        }
        return null;
    }
}
