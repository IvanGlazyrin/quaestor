<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Console\Command;

class AdminInstallCommand extends Command
{
    protected $signature = 'admin:install';
    protected $description = 'Scaffold schema-driven admin (publish UI + root view, create admin/resources). Local; nothing to a registry.';

    public function handle(): int
    {
        // Publish the shipped UI bundle locally. --force refreshes it on
        // reinstall; the bundle is generated, never hand-edited.
        $assets = __DIR__ . '/../ui/dist';
        if (is_dir($assets)) {
            $this->call('vendor:publish', ['--tag' => 'quaestor-assets', '--force' => true]);
        } else {
            $this->warn('UI assets not found at ' . $assets . '; skipping quaestor-assets publish.');
        }

        // Publish the root view for customization. No --force: existing
        // published views are the app's, and must not be overwritten.
        $this->call('vendor:publish', ['--tag' => 'quaestor-views']);

        $dir = config('quaestor.resources_path');
        if (!is_string($dir) || $dir === '') {
            $dir = function_exists('base_path') ? base_path('admin/resources') : getcwd() . '/admin/resources';
        }
        if (!is_dir($dir)) {
            mkdir($dir, 0755, true);
        }

        $example = $dir . '/todos.yaml';
        if (!file_exists($example)) {
            file_put_contents($example, <<<'YAML'
resource: todos
table: todos
label: Todos
icon: check-square
list:
  defaultSort: { field: id, dir: desc }
  searchable: [title]
  columns:
    - { name: id, label: ID, type: number, sortable: true }
    - { name: title, label: Title, type: text, sortable: true }
    - { name: is_done, label: Done, type: switch }
form:
  fields:
    title: { label: Title, type: text, span: left, rules: "required|max:255" }
    is_done: { label: Done, type: switch, span: right }
YAML);
        }

        $this->info('admin:install complete. resources: ' . $dir);
        return self::SUCCESS;
    }
}
