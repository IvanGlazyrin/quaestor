<?php

namespace Quaestor\LaravelPhp;

use Symfony\Component\Yaml\Yaml;

/** Reads + validates admin/resources/*.yaml. YAML single source of truth. */
class SchemaLoader
{
    /** @var array<string,array>|null */
    private ?array $resources = null;

    public function __construct(
        private string $dir,
        private bool $dev = false,
    ) {}

    /** (Re)scan the directory from disk. @return array<string,array> */
    public function load(): array
    {
        $resources = [];
        $files = glob(rtrim($this->dir, '/') . '/*.{yaml,yml}', GLOB_BRACE) ?: [];
        foreach ($files as $file) {
            $res = Yaml::parseFile($file) ?: [];
            $res = $this->normalizeResource($res);
            $this->validate($res, $file);
            $resources[$res['resource']] = $res;
        }
        ksort($resources);
        $this->resources = $resources;
        return $resources;
    }

    /**
     * Parsed resources. Cached after the first access; dev mode re-scans on
     * every access for hot-reload (mirrors the Go SchemaLoader).
     *
     * @return array<string,array>
     */
    public function resources(): array
    {
        if ($this->dev || $this->resources === null) {
            $this->load();
        }
        return $this->resources ?? [];
    }

    public function get(string $name): ?array
    {
        return $this->resources()[$name] ?? null;
    }

    /** @param array<string,mixed> $r */
    public function validate(array $r, string $source = ''): void
    {
        foreach (['resource', 'table', 'label'] as $req) {
            if (empty($r[$req]) || !is_string($r[$req])) {
                throw new \InvalidArgumentException("$source: '$req' required");
            }
        }
        if (!preg_match('/^[A-Za-z_][A-Za-z0-9_]*$/', $r['resource'])) {
            throw new \InvalidArgumentException("$source: invalid resource name");
        }
        if (!preg_match('/^[A-Za-z_][A-Za-z0-9_]*$/', $r['table'])) {
            throw new \InvalidArgumentException("$source: invalid table name");
        }
        // A reorder column reaches SQL as an identifier: reject anything else
        // at load time (the Go loader does the same). Whether it is a real
        // column is checked on the first reorder request - the loader has no
        // database access.
        $reorderColumn = is_array($r['list'] ?? null) ? ($r['list']['reorderColumn'] ?? null) : null;
        if ($reorderColumn !== null && $reorderColumn !== ''
            && (!is_string($reorderColumn) || !preg_match('/^[A-Za-z_][A-Za-z0-9_]*$/', $reorderColumn))) {
            throw new \InvalidArgumentException("$source: invalid reorderColumn");
        }
    }

    /** October CMS v1.1.12 aliases -> canonical Quaestor schema. */
    public function normalizeResource(array $res): array
    {
        $list = is_array($res['list'] ?? null) ? $res['list'] : [];
        if (isset($list['recordsPerPage'])) {
            $list['perPage'] = $list['recordsPerPage'];
        }
        if (isset($list['defaultSort']) && is_array($list['defaultSort'])) {
            $sort = $list['defaultSort'];
            $sort['field'] = $sort['field'] ?? $sort['column'] ?? 'id';
            $sort['dir'] = $sort['dir'] ?? $sort['direction'] ?? 'asc';
            $sort['column'] = $sort['column'] ?? $sort['field'];
            $sort['direction'] = $sort['direction'] ?? $sort['dir'];
            $list['defaultSort'] = $sort;
        }
        if (isset($list['columns']) && is_array($list['columns'])) {
            $list['columns'] = $this->normalizeColumns($list['columns']);
        }
        // October `scopes` is an alias for `filters`; explicit filters win.
        if (!isset($list['filters']) && isset($list['scopes'])) {
            $list['filters'] = $list['scopes'];
        }
        if (isset($list['filters']) && is_array($list['filters'])) {
            $list['filters'] = $this->normalizeFilters($list['filters']);
        }
        $res['list'] = $list;

        $form = is_array($res['form'] ?? null) ? $res['form'] : [];
        $res['form'] = $this->normalizeForm($form);

        // Per-page overrides (create/update/preview) go through the same
        // normalization as the top-level form and customMessages: October
        // applies the page form on top of the base form, so its fields/tabs
        // need the same canonical keys, and page flash messages fall back to
        // flashSave too.
        foreach (['create', 'update', 'preview'] as $page) {
            if (isset($res[$page]) && is_array($res[$page])) {
                $res[$page] = $this->normalizeFormPage($res[$page]);
            }
        }

        $res['customMessages'] = $this->normalizeCustomMessages(
            is_array($res['customMessages'] ?? null) ? $res['customMessages'] : []
        );

        return $res;
    }

    /** @param array<string,mixed> $form */
    private function normalizeForm(array $form): array
    {
        $form['fields'] = $this->normalizeFields($form['fields'] ?? []);
        $form['tabs'] = $this->normalizeTabMap($form['tabs'] ?? []);
        $form['secondaryTabs'] = $this->normalizeTabMap($form['secondaryTabs'] ?? []);
        return $form;
    }

    /** @param array<string,mixed> $page */
    private function normalizeFormPage(array $page): array
    {
        if (isset($page['form']) && is_array($page['form'])) {
            $page['form'] = $this->normalizeForm($page['form']);
        }
        if (isset($page['customMessages']) && is_array($page['customMessages'])) {
            $page['customMessages'] = $this->normalizeCustomMessages($page['customMessages']);
        }
        return $page;
    }

    private function normalizeTabMap(array $tabs): array
    {
        foreach ($tabs as $tab => $fields) {
            $tabs[$tab] = $this->normalizeFields(is_array($fields) ? $fields : []);
        }
        return $tabs;
    }

    private function normalizeColumns(array $columns): array
    {
        $out = [];
        foreach ($columns as $name => $column) {
            if (is_string($column)) $column = ['label' => $column];
            if (!is_array($column)) $column = [];
            $column['name'] = $column['name'] ?? ltrim((string) $name, '@');
            $column['name'] = explode('@', $column['name'])[0];
            $out[] = $column;
        }
        return $out;
    }

    private function normalizeFields(array $fields): array
    {
        $out = [];
        foreach ($fields as $name => $field) {
            if (!is_array($field)) $field = ['type' => is_string($field) ? $field : 'text'];
            [$clean, $suffix] = $this->splitFieldSuffix((string) $name);
            $field['type'] = $field['type'] ?? 'text';
            if ($field['type'] === 'dropdown') $field['type'] = 'select';
            if ($field['type'] === 'datepicker') {
                $field['type'] = ($field['mode'] ?? '') === 'time' ? 'time' : (($field['mode'] ?? '') === 'datetime' ? 'datetime' : 'date');
            }
            // `span: auto` is a valid contract span; keep it lossless (the UI
            // maps auto/adaptive), matching spec/normalize-resource.ts.
            // October `@update/@create/@tab/@vendor/@...` suffixes are stripped
            // from the key but their semantics are preserved as flags.
            if ($suffix === '@update' || ($field['updateOnly'] ?? false)) $field['hiddenOnCreate'] = true;
            if ($suffix === '@create' || ($field['createOnly'] ?? false)) $field['hiddenOnUpdate'] = true;
            if ($suffix === '@update') $field['updateOnly'] = true;
            if ($suffix === '@create') $field['createOnly'] = true;
            if ($suffix === '@tab') {
                $field['tabSuffix'] = true;
                $field['tab'] = $field['tab'] ?? $clean;
            }
            if ($suffix === '@vendor') $field['vendor'] = true;
            if ($suffix !== '' && !in_array($suffix, ['@update', '@create', '@tab', '@vendor'], true)) {
                $field['customSuffix'] = $field['customSuffix'] ?? substr($suffix, 1);
            }
            if (is_array($field['options'] ?? null)) {
                $field['options'] = $this->normalizeOptions($field['options']);
            }
            // `readOnly` is October's documented key; `readonly` is a legacy
            // alias. The specific key wins when non-null and both mirror the
            // result (`readOnly: false` + `readonly: true` => false).
            $readOnly = ($field['readOnly'] ?? $field['readonly'] ?? false) === true;
            $field['readOnly'] = $readOnly;
            $field['readonly'] = $readOnly;
            // `disabled` is independent of readOnly; the contract says boolean.
            $field['disabled'] = ($field['disabled'] ?? false) === true;

            // `required` is a boolean marker; a `required` validation rule
            // implies it. Only a literal boolean true counts. `rules` may be a
            // pipe string or a YAML list (joined with `|`, like TS and Go).
            $rules = $this->rulesString($field['rules'] ?? null);
            $hasRequiredRule = in_array('required', array_map(
                static fn ($rule) => strtolower(trim($rule)),
                explode('|', $rules)
            ), true);
            $rawRequired = ($field['required'] ?? false) === true;
            $field['required'] = $rawRequired || $hasRequiredRule;
            $field['rules'] = $rawRequired && !$hasRequiredRule ? trim('required|' . $rules, '|') : $rules;

            // `hidden` follows the explicit flag or the `hidden` cssClass word.
            $cssClass = $field['cssClass'] ?? null;
            $hiddenByCss = is_string($cssClass)
                && in_array('hidden', preg_split('/\s+/', trim($cssClass)) ?: [], true);
            $field['hidden'] = ($field['hidden'] ?? false) === true || $hiddenByCss;

            if (isset($field['nameFrom']) && !isset($field['labelField'])) $field['labelField'] = $field['nameFrom'];
            if (isset($field['labelField']) && !isset($field['nameFrom'])) $field['nameFrom'] = $field['labelField'];
            if (is_array($field['form'] ?? null)) {
                $nested = $field['form'];
                if (isset($nested['fields']) && is_array($nested['fields'])) $nested = $nested['fields'];
                $field['form'] = $this->normalizeFields($nested);
            }
            $out[$clean] = $field;
        }
        return $out;
    }

    /**
     * October filter definitions may be a map keyed by filter name or a list.
     * Mirrors spec/normalize-resource.ts: the map key becomes `name`, a
     * missing `type` defaults to `group` (October FilterScope), options are
     * canonicalized and nested group filters recurse.
     *
     * @param array<int|string,mixed> $filters
     * @return array<int,array>
     */
    private function normalizeFilters(array $filters): array
    {
        $isList = array_is_list($filters);
        $out = [];
        foreach ($filters as $name => $filter) {
            if (!is_array($filter)) {
                $filter = ['type' => is_string($filter) ? $filter : 'text'];
            }
            $filter['name'] = (string) ($filter['name'] ?? ($isList ? '' : $name));
            $filter['name'] = explode('@', $filter['name'])[0];
            $filter['type'] = $filter['type'] ?? 'group';
            if (is_array($filter['options'] ?? null)) {
                $filter['options'] = $this->normalizeOptions($filter['options']);
            }
            if (isset($filter['filters']) && is_array($filter['filters'])) {
                $filter['filters'] = $this->normalizeFilters($filter['filters']);
            }
            if (isset($filter['nameFrom']) && !isset($filter['labelField'])) $filter['labelField'] = $filter['nameFrom'];
            if (isset($filter['labelField']) && !isset($filter['nameFrom'])) $filter['nameFrom'] = $filter['labelField'];
            $out[] = $filter;
        }
        return $out;
    }

    /**
     * October's FormController falls back from flashCreate/flashUpdate to the
     * deprecated flashSave only when the specific key is missing (nullish).
     *
     * @param array<string,mixed> $messages
     * @return array<string,mixed>
     */
    private function normalizeCustomMessages(array $messages): array
    {
        $save = (string) ($messages['flashSave'] ?? '');
        $messages['notFound'] = (string) ($messages['notFound'] ?? '');
        $messages['flashSave'] = $save;
        $messages['flashCreate'] = array_key_exists('flashCreate', $messages) && $messages['flashCreate'] !== null
            ? (string) $messages['flashCreate']
            : $save;
        $messages['flashUpdate'] = array_key_exists('flashUpdate', $messages) && $messages['flashUpdate'] !== null
            ? (string) $messages['flashUpdate']
            : $save;
        $messages['flashDelete'] = (string) ($messages['flashDelete'] ?? '');
        return $messages;
    }

    /** @return array{0:string,1:string} clean name + `@suffix` ('' when none) */
    private function splitFieldSuffix(string $name): array
    {
        $at = strpos($name, '@');
        if ($at === false || $at === 0) return [$name, ''];
        return [substr($name, 0, $at), substr($name, $at)];
    }

    /**
     * October `rules` may be a pipe string or a YAML list. Lists are joined
     * with `|` (the Laravel separator) so `required` is recognized the same
     * way as in the TS and Go normalizers; non-scalar entries are ignored.
     */
    private function rulesString(mixed $rules): string
    {
        if (is_string($rules)) return $rules;
        if (!is_array($rules)) return '';
        $parts = [];
        foreach ($rules as $rule) {
            if (is_string($rule) || is_int($rule) || is_float($rule)) {
                $rule = (string) $rule;
                if ($rule === '') continue; // same as the TS and Go normalizers
                $parts[] = $rule;
            }
        }
        return implode('|', $parts);
    }

    /**
     * October options may be a map (value => label or value => {label,...});
     * normalize to the canonical list form, like the Go adapter.
     *
     * @param array<int|string,mixed> $options
     * @return array<int,mixed>
     */
    private function normalizeOptions(array $options): array
    {
        if (array_is_list($options)) return $options;
        $out = [];
        foreach ($options as $value => $label) {
            if (is_array($label)) {
                $label['value'] = $label['value'] ?? $value;
                $out[] = $label;
                continue;
            }
            $out[] = ['value' => (string) $value, 'label' => (string) ($label ?? $value)];
        }
        return $out;
    }

    /** @return array<int,array{label:string,items:array<int,array>}> */
    public function navigation(string $baseUrl = '/admin', ?callable $can = null): array
    {
        $groups = [];
        foreach ($this->resources() as $r) {
            if (($r['navigation']['hidden'] ?? false)) continue;
            $perm = $r['permissions']['view'] ?? null;
            if ($can && $perm && !$can($perm)) continue;
            $group = $r['navigation']['group'] ?? 'Основное';
            $groups[$group][] = [
                'resource' => $r['resource'],
                'label' => $r['label'],
                'icon' => $r['icon'] ?? null,
                'url' => rtrim($baseUrl, '/') . '/' . $r['resource'],
                'permission' => $perm,
                'order' => $r['navigation']['order'] ?? 0,
            ];
        }
        ksort($groups);
        return array_map(fn ($label, $items) => ['label' => $label, 'items' => $items], array_keys($groups), $groups);
    }
}
