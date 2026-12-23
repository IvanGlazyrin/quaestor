<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Schema;
use Quaestor\LaravelPhp\SchemaLoader;

/**
 * List reordering (POST {resource}/reorder) against a real Laravel app on
 * sqlite: the three body forms, value permutation vs renumbering, validation,
 * permissions, the Inertia redirect and the transaction.
 */
class ReorderTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        $this->app['config']->set('quaestor.resources_path', __DIR__ . '/../fixtures/advanced-resources');
        $this->app->forgetInstance(SchemaLoader::class);

        Schema::create('sheds', function (Blueprint $table) {
            $table->id();
            $table->string('name');
            $table->integer('sort_order')->nullable();
        });
        Schema::create('crates', function (Blueprint $table) {
            $table->id();
            $table->integer('position')->nullable();
            $table->integer('weight')->nullable();
        });

        DB::table('sheds')->insert([
            ['id' => 1, 'name' => 'One', 'sort_order' => 10],
            ['id' => 2, 'name' => 'Two', 'sort_order' => 20],
            ['id' => 3, 'name' => 'Three', 'sort_order' => 30],
        ]);
        DB::table('crates')->insert([
            ['id' => 1, 'position' => 10, 'weight' => 1],
            ['id' => 2, 'position' => 20, 'weight' => 2],
            ['id' => 3, 'position' => 30, 'weight' => 3],
        ]);
    }

    /** @param list<string> $abilities */
    private function grant(array $abilities = ['sheds.view', 'sheds.manage', 'sheds.create', 'sheds.update', 'sheds.delete']): void
    {
        foreach ($abilities as $ability) {
            // A guest-callable callback: Laravel only allows guests when the
            // first parameter is nullable/defaults to null.
            Gate::define($ability, fn ($user = null) => true);
        }
    }

    /** Ids in the order the sort column defines (ties by id). */
    private function order(string $table = 'sheds', string $column = 'sort_order'): array
    {
        return DB::table($table)->orderBy($column)->orderBy('id')->pluck('id')->map(fn ($id) => (string) $id)->all();
    }

    /** @return array<int,int|null> column value keyed by id */
    private function values(string $table = 'sheds', string $column = 'sort_order'): array
    {
        return DB::table($table)->orderBy('id')->pluck($column, 'id')
            ->map(fn ($v) => $v === null ? null : (int) $v)->all();
    }

    public function test_schema_loader_keeps_list_flags(): void
    {
        $loader = $this->app[SchemaLoader::class];
        $sheds = $loader->get('sheds');
        $crates = $loader->get('crates');
        $posts = $loader->get('posts');

        $this->assertTrue($sheds['list']['reorder']);
        $this->assertSame('sort_order', $sheds['list']['defaultSort']['field']);
        $this->assertSame('position', $crates['list']['reorderColumn']);
        $this->assertTrue($posts['list']['importable']);
        $this->assertTrue($posts['list']['exportable']);
    }

    public function test_ids_form_permutes_the_current_sort_values(): void
    {
        $this->grant();

        $this->postJson('/admin/sheds/reorder', ['ids' => [3, 1, 2]])
            ->assertOk()
            ->assertJson(['ok' => true, 'ids' => ['3', '1', '2']]);

        $this->assertSame(['3', '1', '2'], $this->order());
        // The values are permuted, not renumbered: a move swaps them.
        $this->assertSame([1 => 20, 2 => 30, 3 => 10], $this->values());
    }

    public function test_subset_reorder_keeps_other_records_values(): void
    {
        $this->grant();

        $this->postJson('/admin/sheds/reorder', ['ids' => [3, 1]])->assertOk();

        // 3 -> 10, 1 -> 30, record 2 keeps 20: [3, 2, 1].
        $this->assertSame(['3', '2', '1'], $this->order());
        $this->assertSame([1 => 30, 2 => 20, 3 => 10], $this->values());
    }

    public function test_duplicate_sort_values_are_renumbered_instead_of_a_no_op(): void
    {
        $this->grant();
        DB::table('sheds')->update(['sort_order' => 0]);

        $this->postJson('/admin/sheds/reorder', ['ids' => [2, 1]])->assertOk();

        // Permuting three zeros would change nothing; the table is renumbered
        // along the desired order instead.
        $this->assertSame(['2', '1', '3'], $this->order());
    }

    public function test_position_form_moves_one_record_to_a_rank(): void
    {
        $this->grant();

        $this->postJson('/admin/sheds/reorder', ['id' => 3, 'position' => 1])
            ->assertOk()
            ->assertJsonPath('ids', ['3', '1', '2']);
        $this->assertSame(['3', '1', '2'], $this->order());

        $this->postJson('/admin/sheds/reorder', ['id' => 1, 'position' => 4])->assertStatus(400);
        $this->postJson('/admin/sheds/reorder', ['id' => 999, 'position' => 1])->assertNotFound();
        $this->postJson('/admin/sheds/reorder', ['id' => 1, 'position' => 'x'])->assertStatus(400);
        $this->assertSame(['3', '1', '2'], $this->order());
    }

    public function test_october_wire_form_writes_the_posted_orders(): void
    {
        $this->grant();

        $this->postJson('/admin/sheds/reorder', [
            'record_ids' => [3, 2, 1],
            'sort_orders' => [10, 20, 30],
        ])->assertOk();
        $this->assertSame(['3', '2', '1'], $this->order());
        $this->assertSame(30, (int) DB::table('sheds')->where('id', 1)->value('sort_order'));

        // jQuery form posts send the values as strings.
        $this->postJson('/admin/sheds/reorder', ['record_ids' => ['1'], 'sort_orders' => ['7']])->assertOk();
        $this->assertSame(7, (int) DB::table('sheds')->where('id', 1)->value('sort_order'));

        $this->postJson('/admin/sheds/reorder', ['record_ids' => [1, 2], 'sort_orders' => [1]])
            ->assertStatus(400);
    }

    public function test_malformed_requests_are_rejected_without_writes(): void
    {
        $this->grant();

        $cases = [
            'duplicate ids' => [['ids' => [1, 1]], 400],
            'empty ids' => [['ids' => []], 400],
            'missing form' => [[], 400],
            'unknown id' => [['ids' => [1, 999]], 404],
            'bool id' => [['ids' => [true]], 400],
            'fractional id' => [['ids' => [1.5]], 400],
            'nested id' => [['ids' => [['id' => 1]]], 400],
            'position without id' => [['position' => 1], 400],
            'record_ids without sort_orders' => [['record_ids' => [1]], 400],
            'non-numeric sort order' => [['record_ids' => [1], 'sort_orders' => ['x']], 400],
        ];
        foreach ($cases as $name => [$body, $status]) {
            $this->postJson('/admin/sheds/reorder', $body)->assertStatus($status);
        }

        // A malformed JSON body is a 400, not an empty object.
        $this->call('POST', '/admin/sheds/reorder', [], [], [], ['CONTENT_TYPE' => 'application/json'], '{"ids":')
            ->assertStatus(400);

        // Over the 8 MiB body cap: 413 before parsing.
        $this->call(
            'POST',
            '/admin/sheds/reorder',
            [], [], [], ['CONTENT_TYPE' => 'application/json'],
            '{"ids":["' . str_repeat('a', 8 * 1024 * 1024) . '"]}'
        )->assertStatus(413);

        $this->assertSame(['1', '2', '3'], $this->order());
    }

    public function test_reorder_disabled_on_the_resource_is_400(): void
    {
        $this->grant(['posts.manage', 'posts.update']);

        $this->postJson('/admin/posts/reorder', ['ids' => [1]])
            ->assertStatus(400)
            ->assertJsonPath('ok', false);
    }

    public function test_permissions_manage_and_model_update(): void
    {
        // No abilities at all: the manage guard answers first.
        $this->postJson('/admin/sheds/reorder', ['ids' => [2, 1, 3]])->assertForbidden();

        $this->grant(['sheds.manage']);
        $this->postJson('/admin/sheds/reorder', ['ids' => [2, 1, 3]])->assertForbidden();

        $this->grant(['sheds.update']);
        $this->postJson('/admin/sheds/reorder', ['ids' => [2, 1, 3]])->assertOk();
        $this->assertSame(['2', '1', '3'], $this->order());
    }

    public function test_inertia_request_redirects_to_the_list_with_a_flash(): void
    {
        $this->grant();

        $response = $this->withHeader('X-Inertia', 'true')
            ->postJson('/admin/sheds/reorder', ['ids' => [2, 1, 3]]);

        $response->assertRedirect('/admin/sheds');
        $response->assertSessionHas('success');
        $this->assertSame(['2', '1', '3'], $this->order());
    }

    public function test_a_write_failure_rolls_the_whole_reorder_back(): void
    {
        $this->grant();
        DB::statement(
            "CREATE TRIGGER fail_second BEFORE UPDATE ON sheds WHEN NEW.id = 2
             BEGIN SELECT RAISE(ABORT, 'boom'); END"
        );

        $this->postJson('/admin/sheds/reorder', ['ids' => [3, 1, 2]])->assertStatus(500);

        $this->assertSame(['1', '2', '3'], $this->order());
    }

    public function test_reorder_column_is_configurable(): void
    {
        $this->grant(['crates.manage', 'crates.update']);

        $this->postJson('/admin/crates/reorder', ['ids' => [3, 1, 2]])->assertOk();

        $this->assertSame(['3', '1', '2'], $this->order('crates', 'position'));
        $this->assertSame([1 => 20, 2 => 30, 3 => 10], $this->values('crates', 'position'));
    }

    public function test_missing_and_invalid_reorder_columns_fail_cleanly(): void
    {
        // A reorderColumn that is not a column of the table answers 500
        // before any SQL with that column runs.
        $this->postJson('/admin/missing_order/reorder', ['ids' => [1, 2]])->assertStatus(500);

        // A reorderColumn that is not an identifier is rejected at load time,
        // like the Go loader (the handler keeps the guard as defense in depth).
        $this->expectException(\InvalidArgumentException::class);
        $this->app[SchemaLoader::class]->validate([
            'resource' => 'sheds',
            'table' => 'sheds',
            'label' => 'Sheds',
            'list' => ['reorder' => true, 'reorderColumn' => 'sort order; drop table'],
        ]);
    }

    public function test_url_encoded_ids_array_is_accepted(): void
    {
        $this->grant();

        $this->post('/admin/sheds/reorder', ['ids' => ['3', '1', '2']])->assertOk();

        $this->assertSame(['3', '1', '2'], $this->order());
    }
}
