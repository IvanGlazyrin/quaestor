<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Console\Command;

class AdminInstallCommand extends Command
{
    protected $signature = 'admin:install';
    protected $description = 'Scaffold schema-driven admin (publish UI + create admin/resources). Local; nothing to a registry.';

    public function handle(): int
    {
        // publish embedded UI locally
        $this->call('vendor:publish', ['--tag' => 'quaestor-assets', '--force' => true]);

        $dir = base_path('admin/resources');
        if (!is_dir($dir)) {
            mkdir($dir, 0755, true);
        }

        $example = $dir . '/sensors.yaml';
        if (!file_exists($example)) {
            file_put_contents($example, <<<'YAML'
resource: sensors
table: sensors
label: Датчики
icon: cpu
list:
  defaultSort: { field: id, dir: desc }
  searchable: [serial]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: serial, label: Серийный номер, type: text, sortable: true }
    - { name: is_active, label: Активен, type: switch }
form:
  fields:
    serial: { label: Серийный номер, type: text, span: left, rules: "required|max:64" }
    is_active: { label: Активен, type: switch, span: right }
YAML);
        }

        $this->info('admin:install complete. resources: ' . $dir);
        return self::SUCCESS;
    }
}
