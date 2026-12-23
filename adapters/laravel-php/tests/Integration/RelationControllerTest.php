<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Schema;
use Quaestor\LaravelPhp\SchemaLoader;

/**
 * Relation endpoints against a real Laravel app on sqlite: attached/available
 * reads for pivot and owner-scoped relations, attach/detach/pivot writes,
 * route permissions and the relationManagers form props.
 */
class RelationControllerTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        // Relation fixtures live in their own directory so the CRUD fixture
        // (and its navigation assertion) stays untouched. SchemaLoader is a
        // singleton bound with the configured path: drop it after the change.
        $this->app['config']->set('quaestor.resources_path', __DIR__ . '/../fixtures/relation-resources');
        $this->app->forgetInstance(SchemaLoader::class);

        Schema::create('todos', function (Blueprint $table) {
            $table->id();
            $table->string('title');
            $table->unsignedBigInteger('project_id')->nullable();
        });
        Schema::create('tags', function (Blueprint $table) {
            $table->id();
            $table->string('name');
        });
        Schema::create('todo_tag', function (Blueprint $table) {
            $table->unsignedBigInteger('todo_id');
            $table->unsignedBigInteger('tag_id');
            $table->integer('amount')->nullable();
            $table->unique(['todo_id', 'tag_id']);
        });
        Schema::create('projects', function (Blueprint $table) {
            $table->id();
            $table->string('name');
        });
        Schema::create('comments', function (Blueprint $table) {
            $table->id();
            $table->string('body');
            $table->string('commentable_type');
            $table->unsignedBigInteger('commentable_id');
        });
        Schema::create('notes', function (Blueprint $table) {
            $table->id();
            $table->string('body')->nullable();
            $table->string('subject_type')->nullable();
            $table->unsignedBigInteger('subject_id')->nullable();
        });
        Schema::create('todo_comment', function (Blueprint $table) {
            $table->unsignedBigInteger('todo_id');
            $table->unsignedBigInteger('comment_id');
            $table->string('commentable_type');
            $table->integer('amount')->nullable();
        });

        DB::table('todos')->insert([
            ['id' => 10, 'title' => 'Tenth', 'project_id' => 1],
            ['id' => 11, 'title' => 'Eleventh', 'project_id' => null],
        ]);
        DB::table('tags')->insert([
            ['id' => 1, 'name' => 'North'],
            ['id' => 2, 'name' => 'South'],
            ['id' => 3, 'name' => 'East'],
        ]);
        DB::table('todo_tag')->insert(['todo_id' => 10, 'tag_id' => 1, 'amount' => 5]);
        DB::table('projects')->insert([
            ['id' => 1, 'name' => 'Alpha'],
            ['id' => 2, 'name' => 'Beta'],
        ]);
        DB::table('comments')->insert([
            ['id' => 1, 'body' => 'First comment', 'commentable_type' => 'todos', 'commentable_id' => 10],
            ['id' => 2, 'body' => 'Other comment', 'commentable_type' => 'todos', 'commentable_id' => 11],
        ]);
        DB::table('notes')->insert(['id' => 1, 'body' => 'Note', 'subject_type' => 'App\\Project', 'subject_id' => 1]);
        DB::table('todo_comment')->insert([
            ['todo_id' => 10, 'comment_id' => 1, 'commentable_type' => 'todos', 'amount' => 2],
            // Another morph type on the same pivot: never shown for todos.
            ['todo_id' => 10, 'comment_id' => 2, 'commentable_type' => 'posts', 'amount' => 3],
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

    public function test_relation_index_returns_attached_with_pivot_and_available(): void
    {
        $this->grant(['todos.manage']);

        $data = $this->getJson('/admin/todos/10/tags')->assertOk()->json();

        $this->assertCount(1, $data['attached']);
        $this->assertSame('North', $data['attached'][0]['name']);
        $this->assertSame(5, $data['attached'][0]['_pivot']['amount']);
        $this->assertArrayNotHasKey('__pivot_amount', $data['attached'][0]);

        // Ordered by label; the attached tag is not offered again.
        $this->assertSame(
            [
                ['value' => 3, 'label' => 'East'],
                ['value' => 2, 'label' => 'South'],
            ],
            $data['available']
        );
    }

    public function test_relation_index_pages_searches_and_caps_per_page(): void
    {
        $this->grant(['todos.manage']);

        $rows = [];
        for ($i = 1; $i <= 205; $i++) {
            $rows[] = ['name' => 'Tag' . str_pad((string) $i, 4, '0', STR_PAD_LEFT)];
        }
        DB::table('tags')->insert($rows);

        // Default page size is 50.
        $this->assertCount(50, $this->getJson('/admin/todos/10/tags')->assertOk()->json('available'));

        // page/perPage page attached and available with one offset.
        $page2 = $this->getJson('/admin/todos/10/tags?perPage=2&page=2')->assertOk()->json();
        $this->assertSame([], $page2['attached']);
        // Attached (North) is excluded; available sorts by label: East, South, Tag0001...
        $this->assertSame(['Tag0001', 'Tag0002'], array_column($page2['available'], 'label'));

        // q narrows available by a case-insensitive substring of label.
        $searched = $this->getJson('/admin/todos/10/tags?q=south')->assertOk()->json();
        $this->assertSame(['South'], array_column($searched['available'], 'label'));

        // LIKE metacharacters from the term are escaped, not wildcards.
        DB::table('tags')->insert(['name' => '100% Wool']);
        $percent = $this->getJson('/admin/todos/10/tags?q=' . urlencode('100%'))->assertOk()->json();
        $this->assertSame(['100% Wool'], array_column($percent['available'], 'label'));

        // perPage is capped at 200.
        $this->assertCount(200, $this->getJson('/admin/todos/10/tags?perPage=1000')->assertOk()->json('available'));
    }

    public function test_attach_detach_and_pivot_update_are_persisted(): void
    {
        $this->grant();

        $this->postJson('/admin/todos/10/tags', ['attach' => ['2'], 'pivot' => ['amount' => 7]])
            ->assertOk()
            ->assertJsonPath('available.0.label', 'East');
        $this->assertSame(7, (int) DB::table('todo_tag')->where('todo_id', 10)->where('tag_id', 2)->value('amount'));

        $this->putJson('/admin/todos/10/tags/2', ['pivot' => ['amount' => 9]])->assertOk();
        $this->assertSame(9, (int) DB::table('todo_tag')->where('todo_id', 10)->where('tag_id', 2)->value('amount'));
        $this->assertSame(
            9,
            $this->getJson('/admin/todos/10/tags')->assertOk()->json('attached.1._pivot.amount')
        );

        $this->deleteJson('/admin/todos/10/tags/2')->assertOk();
        $this->assertNull(DB::table('todo_tag')->where('todo_id', 10)->where('tag_id', 2)->first());
    }

    public function test_attach_is_transactional(): void
    {
        $this->grant();

        // tag 1 is already attached (unique pivot pair): the second insert
        // fails and the first (tag 2) must roll back with it.
        $this->postJson('/admin/todos/10/tags', ['attach' => ['2', '1']])->assertStatus(400);

        $this->assertSame(0, DB::table('todo_tag')->where('todo_id', 10)->where('tag_id', 2)->count());
        $this->assertSame(1, DB::table('todo_tag')->where('todo_id', 10)->where('tag_id', 1)->count());
    }

    public function test_relation_permissions_follow_the_go_route_guards(): void
    {
        // The endpoint is a manage surface: view alone is not enough.
        $this->grant(['todos.view']);
        $this->getJson('/admin/todos/10/tags')->assertForbidden();

        $this->grant(['todos.manage']);
        $this->getJson('/admin/todos/10/tags')->assertOk();
        $this->postJson('/admin/todos/10/tags', ['attach' => ['2']])->assertForbidden();
        $this->putJson('/admin/todos/10/tags/1', ['pivot' => ['amount' => 6]])->assertForbidden();
        $this->deleteJson('/admin/todos/10/tags/1')->assertForbidden();

        $this->grant(['todos.create', 'todos.update', 'todos.delete']);
        $this->postJson('/admin/todos/10/tags', ['attach' => ['2']])->assertOk();
        $this->putJson('/admin/todos/10/tags/1', ['pivot' => ['amount' => 6]])->assertOk();
        $this->deleteJson('/admin/todos/10/tags/1')->assertOk();
    }

    public function test_edit_page_carries_relation_manager_props(): void
    {
        $this->grant(['todos.manage', 'todos.update']);

        $props = $this->inertiaGet('/admin/todos/10/edit')->assertOk()->json('props');

        $this->assertSame('North', $props['relationManagers']['tags']['attached'][0]['name']);
        $this->assertSame(5, $props['relationManagers']['tags']['attached'][0]['_pivot']['amount']);
        $this->assertSame(['East', 'South'], array_column($props['relationManagers']['tags']['available'], 'label'));

        // morphMany is owner scoped: the comment of todo 11 is not listed.
        $this->assertSame(['First comment'], array_column($props['relationManagers']['comments']['attached'], 'body'));

        // belongsTo resolves the owner FK.
        $this->assertSame('Alpha', $props['relationManagers']['project_id']['attached'][0]['name']);
    }

    public function test_has_many_relation_create_and_delete(): void
    {
        $this->grant();

        $this->postJson('/admin/todos/10/comments', ['data' => ['body' => 'New comment']])->assertOk();
        $row = DB::table('comments')->where('body', 'New comment')->first();
        $this->assertNotNull($row);
        $this->assertSame(10, (int) $row->commentable_id);
        $this->assertSame('todos', $row->commentable_type);

        $this->putJson('/admin/todos/10/comments/' . $row->id, ['data' => ['body' => 'Edited']])->assertOk();
        $this->assertSame('Edited', DB::table('comments')->where('id', $row->id)->value('body'));

        $this->deleteJson('/admin/todos/10/comments/' . $row->id)->assertOk();
        $this->assertNull(DB::table('comments')->where('id', $row->id)->first());
    }

    public function test_create_related_attaches_the_new_row(): void
    {
        $this->grant();

        $this->postJson('/admin/todos/10/tags', ['data' => ['name' => 'West']])->assertOk();

        $west = DB::table('tags')->where('name', 'West')->first();
        $this->assertNotNull($west);
        $this->assertSame(1, DB::table('todo_tag')->where('todo_id', 10)->where('tag_id', $west->id)->count());
    }

    public function test_belongs_to_attach_and_detach(): void
    {
        $this->grant();

        $this->postJson('/admin/todos/11/project_id', ['attach' => ['2']])->assertOk();
        $this->assertSame(2, (int) DB::table('todos')->where('id', 11)->value('project_id'));
        $this->assertSame('Beta', $this->getJson('/admin/todos/11/project_id')->assertOk()->json('attached.0.name'));

        // The remove action of a belongsTo manager clears the owner FK and
        // deletes the addressed related row (the Go reference's behavior).
        $this->deleteJson('/admin/todos/11/project_id/2')->assertOk();
        $this->assertNull(DB::table('todos')->where('id', 11)->value('project_id'));
        $this->assertNull(DB::table('projects')->where('id', 2)->first());
    }

    public function test_morph_to_read_attach_and_clear(): void
    {
        $this->grant();

        $this->assertSame('Alpha', $this->getJson('/admin/notes/1/subject')->assertOk()->json('attached.0.name'));

        $this->postJson('/admin/notes/1/subject', ['attach' => ['2']])->assertOk();
        $this->assertSame(2, (int) DB::table('notes')->where('id', 1)->value('subject_id'));
        $this->assertSame('App\\Project', DB::table('notes')->where('id', 1)->value('subject_type'));

        $this->deleteJson('/admin/notes/1/subject/2')->assertOk();
        $this->assertNull(DB::table('notes')->where('id', 1)->value('subject_id'));
        $this->assertNull(DB::table('notes')->where('id', 1)->value('subject_type'));
    }

    public function test_relation_query_error_is_500_and_edit_props_degrade(): void
    {
        $this->grant(['todos.manage', 'todos.update']);

        $this->getJson('/admin/todos/10/broken')->assertStatus(500);

        // A broken relation degrades to empty data instead of failing the page.
        $props = $this->inertiaGet('/admin/todos/10/edit')->assertOk()->json('props');
        $this->assertSame(['attached' => [], 'available' => []], $props['relationManagers']['broken']);
    }

    public function test_allow_flags_are_enforced_server_side(): void
    {
        $this->grant();

        $this->getJson('/admin/todos/10/locked_tags')->assertOk();
        $this->postJson('/admin/todos/10/locked_tags', ['data' => ['name' => 'X']])->assertForbidden();
        $this->deleteJson('/admin/todos/10/locked_tags/1')->assertForbidden();
    }

    public function test_morph_to_many_scopes_by_morph_type(): void
    {
        $this->grant();

        $data = $this->getJson('/admin/todos/10/shared_comments')->assertOk()->json();
        // Only the pivot rows of this owner's morph type are attached.
        $this->assertSame(['First comment'], array_column($data['attached'], 'body'));
        // The other type's row is still offered for this type.
        $this->assertSame([2], array_column($data['available'], 'value'));

        $this->postJson('/admin/todos/10/shared_comments', ['attach' => ['3']])->assertOk();
        $this->assertSame(
            'todos',
            DB::table('todo_comment')->where('todo_id', 10)->where('comment_id', 3)->value('commentable_type')
        );
    }

    public function test_unknown_resource_relation_and_invalid_payload(): void
    {
        $this->grant();

        $this->getJson('/admin/nope/10/tags')->assertNotFound();
        $this->getJson('/admin/todos/10/nope')->assertNotFound();
        // A relation segment must be an identifier.
        $this->getJson('/admin/todos/10/2')->assertNotFound();

        // attach must be ids, pivot/data must be objects.
        $this->postJson('/admin/todos/10/tags', ['attach' => [['nested']]])->assertStatus(400);
        $this->postJson('/admin/todos/10/tags', ['attach' => ['2'], 'pivot' => 'nope'])->assertStatus(400);
        $this->postJson('/admin/todos/10/tags', ['attach' => ['2'], 'pivot' => [7]])->assertStatus(400);
        $this->postJson('/admin/todos/10/tags', ['data' => ['New']])->assertStatus(400);
        $this->putJson('/admin/todos/10/tags/1', ['pivot' => 'nope'])->assertStatus(400);
    }
}
