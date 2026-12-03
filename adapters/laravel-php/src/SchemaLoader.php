<?php

namespace Quaestor\LaravelPhp;

use Symfony\Component\Yaml\Yaml;

/** Reads + validates admin/resources/*.yaml. YAML single source of truth. */
class SchemaLoader
{
    public function __construct(
        private string $dir,
        private bool $dev = false,
    ) {}

    /** @return array<string,array> */
    public function load(): array
    {
        $resources = [];
        $files = glob(rtrim($this->dir, '/') . '/*.{yaml,yml}', GLOB_BRACE) ?: [];
        foreach ($files as $file) {
            $res = Yaml::parseFile($file) ?: [];
            $this->validate($res, $file);
            $resources[$res['resource']] = $res;
        }
        ksort($resources);
        return $resources;
    }

    public function get(string $name): ?array
    {
        return $this->load()[$name] ?? null; // hot-reload in dev; safe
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

    /** @return array<int,array{label:string,items:array<int,array>}> */
    public function navigation(string $baseUrl = '/admin', ?callable $can = null): array
    {
        $groups = [];
        foreach ($this->load() as $r) {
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
