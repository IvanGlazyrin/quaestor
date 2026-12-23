<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Schema;
use Quaestor\LaravelPhp\ActionContext;
use Quaestor\LaravelPhp\SchemaLoader;

/**
 * October-style `onXxx` record actions (POST {resource}/{id}/actions/{handler})
 * against a real Laravel app: the config registry, the response envelope,
 * permissions and failure modes.
 */
class ActionTest extends TestCase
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
        DB::table('sheds')->insert([
            ['id' => 1, 'name' => 'One', 'sort_order' => 10],
            ['id' => 2, 'name' => 'Two', 'sort_order' => 20],
        ]);
    }

    /** @param list<string> $abilities */
    private function grant(array $abilities = ['sheds.view', 'sheds.manage', 'sheds.update', 'sheds.delete']): void
    {
        foreach ($abilities as $ability) {
            Gate::define($ability, fn ($user = null) => true);
        }
    }

    /** @param array<string,mixed> $actions */
    private function actions(array $actions): void
    {
        $this->app['config']->set('quaestor.actions', $actions);
    }

    public function test_action_dispatches_the_configured_handler(): void
    {
        $this->grant();
        $seen = null;
        $this->actions([
            'sheds.onSave' => function (ActionContext $ctx) use (&$seen) {
                $seen = $ctx;
                return [
                    'data' => ['serial' => 'SN-9'],
                    'redirect' => '/admin/sheds',
                    'flash' => ['type' => 'success', 'message' => 'Saved'],
                ];
            },
        ]);

        $this->postJson('/admin/sheds/1/actions/onSave', ['serial' => 'SN-1', 'force' => true])
            ->assertOk()
            ->assertJson([
                'ok' => true,
                'handler' => 'onSave',
                'data' => ['serial' => 'SN-9'],
                'redirect' => '/admin/sheds',
                'flash' => ['type' => 'success', 'message' => 'Saved'],
            ]);

        $this->assertSame('sheds', $seen->resource['resource']);
        $this->assertSame('1', $seen->id);
        $this->assertSame('SN-1', $seen->data['serial']);
        $this->assertTrue($seen->data['force']);
        $this->assertSame('POST', $seen->request->method());
        $this->assertSame('One', $seen->record['name']);
    }

    public function test_class_and_invokable_handlers_resolve(): void
    {
        $this->grant();
        $this->actions([
            'sheds.onClass' => [ActionHandlers::class, 'save'],
            'sheds.onInvokable' => InvokableAction::class,
        ]);

        $this->postJson('/admin/sheds/1/actions/onClass')
            ->assertOk()
            ->assertJsonPath('data.id', '1');
        $this->postJson('/admin/sheds/1/actions/onInvokable')
            ->assertOk()
            ->assertJsonPath('data.via', 'invokable');
    }

    public function test_wildcard_fallback_and_exact_precedence(): void
    {
        $this->grant();
        $this->actions([
            '*.onCheck' => fn () => ['data' => ['via' => 'wildcard']],
        ]);

        $this->postJson('/admin/sheds/1/actions/onCheck')->assertOk()->assertJsonPath('data.via', 'wildcard');

        $this->actions([
            '*.onCheck' => fn () => ['data' => ['via' => 'wildcard']],
            'sheds.onCheck' => fn () => ['data' => ['via' => 'exact']],
        ]);
        $this->postJson('/admin/sheds/1/actions/onCheck')->assertOk()->assertJsonPath('data.via', 'exact');
    }

    public function test_unknown_handler_is_404(): void
    {
        $this->grant();
        $this->actions([]);

        $this->postJson('/admin/sheds/1/actions/onMissing')
            ->assertNotFound()
            ->assertJsonPath('ok', false)
            ->assertJsonPath('handler', 'onMissing');
    }

    public function test_handler_exception_is_500_and_logged(): void
    {
        $this->grant();
        Log::spy();
        $this->actions([
            'sheds.onBoom' => function () {
                throw new \RuntimeException('device offline');
            },
        ]);

        $this->postJson('/admin/sheds/1/actions/onBoom')
            ->assertStatus(500)
            ->assertJsonPath('ok', false);

        Log::shouldHaveReceived('error')->atLeast()->once();
    }

    public function test_permissions_manage_and_model_update(): void
    {
        $this->actions(['sheds.onSave' => fn () => []]);

        $this->grant(['sheds.view']);
        $this->postJson('/admin/sheds/1/actions/onSave')->assertForbidden();

        $this->grant(['sheds.manage']);
        $this->postJson('/admin/sheds/1/actions/onSave')->assertForbidden();

        $this->grant(['sheds.update']);
        $this->postJson('/admin/sheds/1/actions/onSave')->assertOk();
    }

    public function test_per_action_permission_override_allows_model_delete(): void
    {
        $this->grant(['sheds.manage', 'sheds.delete']);
        $this->actions([
            'sheds.onDelete' => ['handler' => fn () => [], 'permission' => 'modelDelete'],
        ]);

        // modelUpdate is not granted, modelDelete is.
        $this->postJson('/admin/sheds/1/actions/onDelete')->assertOk();
    }

    public function test_per_action_permission_override_denies_without_it(): void
    {
        $this->grant(['sheds.manage', 'sheds.update']);
        $this->actions([
            'sheds.onDelete' => ['handler' => fn () => [], 'permission' => 'modelDelete'],
        ]);

        $this->postJson('/admin/sheds/1/actions/onDelete')->assertForbidden();
    }

    public function test_literal_permission_and_empty_override(): void
    {
        $this->grant(['sheds.manage', 'sheds.special']);
        $this->actions([
            'sheds.onSpecial' => ['handler' => fn () => [], 'permission' => 'sheds.special'],
            // An empty key skips the model check: manage is enough.
            'sheds.onOpen' => ['handler' => fn () => [], 'permission' => ''],
        ]);

        $this->postJson('/admin/sheds/1/actions/onSpecial')->assertOk();
        $this->postJson('/admin/sheds/1/actions/onOpen')->assertOk();
    }

    public function test_the_record_must_exist_before_the_handler_runs(): void
    {
        $this->grant();
        $called = false;
        $this->actions([
            'sheds.onSave' => function () use (&$called) {
                $called = true;
                return [];
            },
        ]);

        $this->postJson('/admin/sheds/999/actions/onSave')->assertNotFound();

        $this->assertFalse($called);
    }

    public function test_invalid_json_body_is_400_and_oversized_is_413(): void
    {
        $this->grant();
        $called = false;
        $this->actions([
            'sheds.onSave' => function () use (&$called) {
                $called = true;
                return [];
            },
        ]);

        $this->call('POST', '/admin/sheds/1/actions/onSave', [], [], [], ['CONTENT_TYPE' => 'application/json'], '{"serial":')
            ->assertStatus(400);
        $this->postJson('/admin/sheds/1/actions/onSave', [1, 2])->assertStatus(400);
        $this->call(
            'POST',
            '/admin/sheds/1/actions/onSave',
            [], [], [], ['CONTENT_TYPE' => 'application/json'],
            '{"x":"' . str_repeat('a', 8 * 1024 * 1024) . '"}'
        )->assertStatus(413);

        $this->assertFalse($called);
    }

    public function test_form_encoded_body_reaches_the_handler(): void
    {
        $this->grant();
        $got = null;
        $this->actions([
            'sheds.onSave' => function (ActionContext $ctx) use (&$got) {
                $got = $ctx->data;
                return [];
            },
        ]);

        $this->post('/admin/sheds/1/actions/onSave', ['serial' => 'SN-1', 'tag' => ['a', 'b']])->assertOk();

        $this->assertSame('SN-1', $got['serial']);
        $this->assertSame(['a', 'b'], $got['tag']);
    }

    public function test_action_route_is_post_only(): void
    {
        $this->grant();
        $called = false;
        $this->actions([
            'sheds.onSave' => function () use (&$called) {
                $called = true;
                return [];
            },
        ]);

        $this->get('/admin/sheds/1/actions/onSave')->assertStatus(405);

        $this->assertFalse($called);
    }
}

/** Static-method action handler: config addresses it as [class, method]. */
class ActionHandlers
{
    public static function save(ActionContext $ctx): array
    {
        return ['data' => ['id' => $ctx->id]];
    }
}

/** Invokable action handler: config addresses it by class name. */
class InvokableAction
{
    public function __invoke(ActionContext $ctx): array
    {
        return ['data' => ['via' => 'invokable']];
    }
}
