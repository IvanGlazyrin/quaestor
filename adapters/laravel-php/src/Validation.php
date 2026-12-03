<?php

namespace Quaestor\LaravelPhp;

/** Minimal Laravel-style `rules` validation server-side (mirrors UI). */
class Validation
{
    /** @return array<string,array<int,string>> */
    public static function validate(?array $form, array $data): array
    {
        $errors = [];
        foreach (QueryBuilder::flattenFields($form) as $name => $schema) {
            if (($schema['readonly'] ?? false) || ($schema['hidden'] ?? false)) continue;
            $value = $data[$name] ?? null;
            $label = $schema['label'] ?? ucfirst(str_replace('_', ' ', $name));
            foreach (self::parseRules($schema['rules'] ?? '') as $rule) {
                if ($msg = self::check($value, array_key_exists($name, $data), $rule, $label)) {
                    $errors[$name][] = $msg;
                }
            }
        }
        return $errors;
    }

    /** @return array<int,array{name:string,params:array<int,string>}> */
    public static function parseRules(string $rules): array
    {
        $out = [];
        foreach (array_filter(array_map('trim', explode('|', $rules))) as $token) {
            if (str_contains($token, ':')) {
                [$name, $arg] = explode(':', $token, 2);
                $out[] = ['name' => strtolower($name), 'params' => array_map('trim', explode(',', $arg))];
            } else {
                $out[] = ['name' => strtolower($token), 'params' => []];
            }
        }
        return $out;
    }

    private static function check(mixed $value, bool $present, array $rule, string $label): ?string
    {
        $s = is_scalar($value) ? (string) $value : (is_array($value) ? '' : '');
        $name = $rule['name'];
        if ($name === 'required') {
            return (!$present || self::isEmpty($value)) ? "$label обязательно." : null;
        }
        if (in_array($name, ['nullable', 'sometimes'], true)) return null;
        if (self::isEmpty($value)) return null;

        switch ($name) {
            case 'max':
                if (self::length($value) > (float) ($rule['params'][0] ?? PHP_INT_MAX)) return "$label не должно превышать {$rule['params'][0]}.";
                break;
            case 'min':
                if (self::length($value) < (float) ($rule['params'][0] ?? 0)) return "$label должно быть не менее {$rule['params'][0]}.";
                break;
            case 'numeric':
                if (!is_numeric($s)) return "$label должно быть числом.";
                break;
            case 'integer':
                if (filter_var($s, FILTER_VALIDATE_INT) === false) return "$label должно быть целым числом.";
                break;
            case 'boolean':
                if (!filter_var($s, FILTER_VALIDATE_BOOLEAN, FILTER_NULL_ON_FAILURE) === false && !in_array($s, ['0','1','true','false'], true) && !is_bool($value)) return "$label должно быть булевым.";
                break;
            case 'email':
                if (!filter_var($s, FILTER_VALIDATE_EMAIL)) return "$label должно быть корректным email.";
                break;
            case 'in':
                if (!in_array($s, $rule['params'], true)) return "$label содержит недопустимое значение.";
                break;
            case 'not_in':
                if (in_array($s, $rule['params'], true)) return "$label содержит недопустимое значение.";
                break;
        }
        return null;
    }

    private static function isEmpty(mixed $v): bool
    {
        return $v === null || $v === '' || $v === [] || (is_string($v) && trim($v) === '');
    }

    private static function length(mixed $v): float
    {
        if (is_numeric($v)) return (float) $v;
        if (is_array($v)) return count($v);
        return (float) strlen((string) $v);
    }
}
