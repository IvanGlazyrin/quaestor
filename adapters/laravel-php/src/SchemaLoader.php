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
        if (isset($list['filters']) && is_array($list['filters'])) {
            $list['filters'] = array_values($list['filters']);
        }
        $res['list'] = $list;

        $form = is_array($res['form'] ?? null) ? $res['form'] : [];
        $form['fields'] = $this->normalizeFields($form['fields'] ?? []);
        $form['tabs'] = $this->normalizeTabMap($form['tabs'] ?? []);
        $form['secondaryTabs'] = $this->normalizeTabMap($form['secondaryTabs'] ?? []);
        $res['form'] = $form;

        return $res;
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
            $clean = explode('@', (string) $name)[0];
            $field['type'] = $field['type'] ?? 'text';
            if ($field['type'] === 'dropdown') $field['type'] = 'select';
            if ($field['type'] === 'datepicker') {
                $field['type'] = ($field['mode'] ?? '') === 'time' ? 'time' : (($field['mode'] ?? '') === 'datetime' ? 'datetime' : 'date');
            }
            if (($field['span'] ?? null) === 'auto') $field['span'] = 'adaptive';
            $field['readonly'] = (bool) ($field['readOnly'] ?? $field['readonly'] ?? false);
            $field['readOnly'] = $field['readonly'];
            if (($field['required'] ?? false) === true) {
                $field['rules'] = trim('required|' . ($field['rules'] ?? ''), '|');
            }
            if (isset($field['nameFrom']) && !isset($field['labelField'])) $field['labelField'] = $field['nameFrom'];
            if (is_array($field['form'] ?? null)) {
                $nested = $field['form'];
                if (isset($nested['fields']) && is_array($nested['fields'])) $nested = $nested['fields'];
                $field['form'] = $this->normalizeFields($nested);
            }
            $out[$clean] = $field;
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
