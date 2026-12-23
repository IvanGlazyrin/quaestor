<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Schema;
use Quaestor\LaravelPhp\Contract;
use Quaestor\LaravelPhp\QueryBuilder;
use Quaestor\LaravelPhp\SchemaLoader;

/**
 * The controller against a real Laravel query builder on sqlite: props come
 * from the schema whitelist, not from the table shape, and the Inertia page
 * is a real framework response.
 */
class AdminControllerTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        Schema::create('todos', function (Blueprint $table) {
            $table->id();
            $table->string('title');
            $table->boolean('done')->default(false);
            $table->string('secret_token')->nullable();
            $table->string('remember_token')->nullable();
        });

        DB::table('todos')->insert([
            ['title' => 'First', 'done' => false, 'secret_token' => 'secret-1', 'remember_token' => 'remember-1'],
            ['title' => 'Second', 'done' => true, 'secret_token' => 'secret-2', 'remember_token' => 'remember-2'],
            ['title' => 'Third', 'done' => false, 'secret_token' => 'secret-3', 'remember_token' => 'remember-3'],
        ]);
    }

    /** @param list<string> $abilities */
    private function grant(array $abilities = ['todos.view', 'todos.manage', 'todos.create', 'todos.update', 'todos.delete']): void
    {
        foreach ($abilities as $ability) {
            // A guest-callable callback: Laravel only allows guests when the
            // first parameter is nullable/defaults to null.
            Gate::define($ability, fn ($user = null) => true);
        }
    }

    public function test_index_renders_resource_index_with_schema_props(): void
    {
        $this->grant();

        $response = $this->inertiaGet('/admin/todos');
        $response->assertOk();

        $page = $response->json();
        $this->assertSame('ResourceIndex', $page['component']);
        $this->assertSame('/admin/todos', $page['url']);

        $props = $page['props'];
        $this->assertSame(Contract::VERSION, $props['contractVersion']);
        $this->assertSame('todos', $props['resource']['resource']);
        $this->assertSame('Todos', $props['resource']['label']);
        $this->assertSame('/admin/todos', $props['baseUrl']);

        $this->assertSame(3, $props['records']['total']);
        $this->assertSame(2, $props['records']['perPage']);
        $this->assertSame(1, $props['records']['currentPage']);
        $this->assertSame(2, $props['records']['lastPage']);
        $this->assertSame(1, $props['records']['from']);
        $this->assertSame(2, $props['records']['to']);
        $this->assertCount(2, $props['records']['data']);
        $this->assertSame('First', $props['records']['data'][0]['title']);
        $this->assertSame('Second', $props['records']['data'][1]['title']);
        $this->assertTrue((bool) $props['records']['data'][1]['done']);

        $this->assertSame(
            ['page' => 1, 'perPage' => 2, 'sort' => 'id', 'dir' => 'asc', 'search' => '', 'filters' => []],
            $props['query']
        );

        // Only the schema columns reach the props: the table also has
        // secret_token (a described password, never read back) and
        // remember_token (not described at all).
        foreach ($props['records']['data'] as $row) {
            $this->assertSame(['id', 'title', 'done'], array_keys($row));
        }

        $this->assertSame(
            ['todos.view', 'todos.manage', 'todos.create', 'todos.update', 'todos.delete'],
            $props['permissions']
        );
        foreach (['canManage', 'canView', 'canCreate', 'canUpdate', 'canDelete'] as $flag) {
            $this->assertTrue($props[$flag], $flag . ' must be true for a fully granted user');
        }
        $this->assertSame('todos', $props['navigation'][0]['items'][0]['resource']);
        $this->assertSame('/admin/todos', $props['navigation'][0]['items'][0]['url']);
    }

    public function test_index_search_and_pagination_run_real_sql(): void
    {
        $this->grant();

        $props = $this->inertiaGet('/admin/todos?search=Sec')->assertOk()->json('props');
        $this->assertSame(1, $props['records']['total']);
        $this->assertCount(1, $props['records']['data']);
        $this->assertSame('Second', $props['records']['data'][0]['title']);

        $props = $this->inertiaGet('/admin/todos?page=2')->assertOk()->json('props');
        $this->assertSame(3, $props['records']['total']);
        $this->assertSame(2, $props['records']['currentPage']);
        $this->assertSame(3, $props['records']['from']);
        $this->assertSame(3, $props['records']['to']);
        $this->assertCount(1, $props['records']['data']);
        $this->assertSame('Third', $props['records']['data'][0]['title']);
    }

    public function test_index_is_forbidden_without_permissions(): void
    {
        $this->inertiaGet('/admin/todos')->assertForbidden();
    }

    public function test_index_with_only_view_permission_reports_no_manage_flags(): void
    {
        $this->grant(['todos.view']);

        $props = $this->inertiaGet('/admin/todos')->assertOk()->json('props');
        $this->assertSame(['todos.view'], $props['permissions']);
        $this->assertTrue($props['canView']);
        foreach (['canManage', 'canCreate', 'canUpdate', 'canDelete'] as $flag) {
            $this->assertFalse($props[$flag], $flag . ' must be false without the manage/model key');
        }
    }

    public function test_edit_returns_only_schema_columns(): void
    {
        $this->grant(['todos.manage', 'todos.update']);

        $response = $this->inertiaGet('/admin/todos/1/edit');
        $response->assertOk();

        $page = $response->json();
        $this->assertSame('ResourceForm', $page['component']);
        $props = $page['props'];
        $this->assertSame('edit', $props['mode']);
        $this->assertSame('/admin/todos/1', $props['submitUrl']);
        $this->assertSame('put', $props['method']);
        $this->assertSame(Contract::VERSION, $props['contractVersion']);

        $record = $props['record'];
        $schema = $this->app[SchemaLoader::class]->get('todos');
        $this->assertSame(QueryBuilder::selectColumns($schema), array_keys($record));
        $this->assertSame(1, $record['id']);
        $this->assertSame('First', $record['title']);
        $this->assertArrayNotHasKey('secret_token', $record);
        $this->assertArrayNotHasKey('remember_token', $record);
    }

    public function test_unknown_resource_is_404(): void
    {
        $this->inertiaGet('/admin/nope')->assertNotFound();
    }

    public function test_upload_fails_closed_without_resource_when_gate_is_configured(): void
    {
        $this->post('/admin/upload')->assertForbidden();
    }
}
