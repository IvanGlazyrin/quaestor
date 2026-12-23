<?php

namespace Quaestor\LaravelPhp\Tests\Integration;

use Illuminate\Database\Schema\Blueprint;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Gate;
use Illuminate\Support\Facades\Schema;
use Quaestor\LaravelPhp\SchemaLoader;

/**
 * CSV import/export (list.exportable / list.importable) against a real Laravel
 * app on sqlite: the opt-in, the CSV shape, the column whitelist, validation
 * and permissions.
 */
class ImportExportTest extends TestCase
{
    protected function setUp(): void
    {
        parent::setUp();

        $this->app['config']->set('quaestor.resources_path', __DIR__ . '/../fixtures/advanced-resources');
        $this->app->forgetInstance(SchemaLoader::class);

        Schema::create('posts', function (Blueprint $table) {
            $table->id();
            $table->string('title');
            $table->text('body')->nullable();
            $table->string('secret_token')->nullable();
        });
    }

    /** @param list<string> $abilities */
    private function grant(array $abilities = ['posts.view', 'posts.manage', 'posts.create', 'posts.update', 'posts.delete']): void
    {
        foreach ($abilities as $ability) {
            Gate::define($ability, fn ($user = null) => true);
        }
    }

    public function test_export_and_import_are_opt_in_per_resource(): void
    {
        // sheds enables reorder only: no export/import.
        $this->grant(['sheds.view', 'sheds.manage', 'sheds.create']);

        $this->get('/admin/sheds/export')->assertNotFound();
        $this->post('/admin/sheds/import')->assertNotFound();
    }

    public function test_export_returns_utf8_csv_with_bom_and_declared_columns(): void
    {
        $this->grant();
        DB::table('posts')->insert([
            ['title' => 'Первый', 'body' => 'hidden'],
            ['title' => 'Second', 'body' => 'hidden'],
        ]);

        $response = $this->get('/admin/posts/export?sort=title&dir=asc')->assertOk();

        $response->assertHeader('Content-Type', 'text/csv; charset=utf-8');
        $disposition = $response->headers->get('Content-Disposition');
        $this->assertStringContainsString('attachment', $disposition);
        $this->assertStringContainsString('.csv', $disposition);

        $content = $response->getContent();
        $this->assertStringStartsWith("\xEF\xBB\xBF", $content);

        $lines = explode("\n", trim(substr($content, 3)));
        // Only the declared visible list columns: body is not one of them.
        $this->assertSame('id,title', $lines[0]);
        // Ascending: ASCII 'Second' sorts before the Cyrillic 'Первый'.
        $this->assertSame('2,Second', $lines[1]);
        $this->assertSame('1,Первый', $lines[2]);
    }

    public function test_export_honors_search_selection(): void
    {
        $this->grant();
        DB::table('posts')->insert([
            ['title' => 'Первый'],
            ['title' => 'Second'],
        ]);

        $content = $this->get('/admin/posts/export?search=Перв')->assertOk()->getContent();
        $lines = explode("\n", trim(substr($content, 3)));

        $this->assertCount(2, $lines);
        $this->assertSame('1,Первый', $lines[1]);
    }

    public function test_export_neutralizes_formula_injection(): void
    {
        $this->grant();
        DB::table('posts')->insert([
            ['title' => '=1+1'],
            ['title' => '@cmd'],
            ['title' => '-5'],
            ['title' => '-abc'],
            ['title' => '+SUM(A1)'],
        ]);

        $content = $this->get('/admin/posts/export')->assertOk()->getContent();
        $lines = explode("\n", trim(substr($content, 3)));

        $this->assertSame("1,'=1+1", $lines[1]);
        $this->assertSame("2,'@cmd", $lines[2]);
        // A negative number is data, a formula-looking dash is neutralized.
        $this->assertSame('3,-5', $lines[3]);
        $this->assertSame("4,'-abc", $lines[4]);
        $this->assertSame("5,'+SUM(A1)", $lines[5]);
    }

    public function test_export_requires_view_permissions(): void
    {
        $this->grant(['posts.manage']);
        $this->get('/admin/posts/export')->assertForbidden();

        $this->grant(['posts.view']);
        $this->get('/admin/posts/export')->assertOk();
    }

    public function test_import_creates_rows_and_skips_empty_ones(): void
    {
        $this->grant();
        $csv = "title,body,unknown\nНовый,Текст,x\n\n,,\n";

        $response = $this->post('/admin/posts/import', [
            'file' => UploadedFile::fake()->createWithContent('rows.csv', $csv),
        ])->assertOk();

        $response->assertJson(['imported' => 1, 'skipped' => 1]);
        $this->assertSame(1, DB::table('posts')->count());
        $row = DB::table('posts')->first();
        $this->assertSame('Новый', $row->title);
        $this->assertSame('Текст', $row->body);
    }

    public function test_import_whitelists_columns(): void
    {
        $this->grant();

        $this->post('/admin/posts/import', [
            'file' => UploadedFile::fake()->createWithContent('rows.csv', "title,secret_token\nNew,leak\n"),
        ])->assertOk()->assertJson(['imported' => 1]);

        $row = DB::table('posts')->first();
        $this->assertSame('New', $row->title);
        // A table column the form does not describe is not importable.
        $this->assertNull($row->secret_token);
    }

    public function test_import_validates_rows_and_reports_errors(): void
    {
        $this->grant();

        $response = $this->post('/admin/posts/import', [
            'file' => UploadedFile::fake()->createWithContent('rows.csv', "title,body\n,No title\n"),
        ])->assertOk();

        $response->assertJson(['imported' => 0, 'skipped' => 1]);
        $errors = $response->json('errors');
        $this->assertCount(1, $errors);
        $this->assertStringContainsString('row 2', $errors[0]);
        $this->assertStringContainsString('title', $errors[0]);
        $this->assertSame(0, DB::table('posts')->count());
    }

    public function test_import_accepts_a_raw_csv_body(): void
    {
        $this->grant();

        $this->call('POST', '/admin/posts/import', [], [], [], ['CONTENT_TYPE' => 'text/csv'], "title\nRaw\n")
            ->assertOk()
            ->assertJson(['imported' => 1]);

        $this->assertSame('Raw', DB::table('posts')->value('title'));
    }

    public function test_import_rejects_a_header_without_importable_columns(): void
    {
        $this->grant();

        $this->post('/admin/posts/import', [
            'file' => UploadedFile::fake()->createWithContent('rows.csv', "unknown\nx\n"),
        ])->assertStatus(400)->assertJsonPath('imported', 0);
    }

    public function test_import_enforces_permissions_and_size_limit(): void
    {
        $file = fn () => UploadedFile::fake()->createWithContent('rows.csv', "title\nX\n");

        $this->grant(['posts.manage']);
        $this->post('/admin/posts/import', ['file' => $file()])->assertForbidden();

        $this->grant(['posts.create']);
        $this->post('/admin/posts/import', ['file' => $file()])->assertOk();

        // 10 MiB cap: a raw body over it is rejected before CSV parsing.
        $this->call(
            'POST',
            '/admin/posts/import',
            [], [], [], ['CONTENT_TYPE' => 'text/csv'],
            str_repeat('a', 10 * 1024 * 1024 + 1)
        )->assertStatus(413);
    }
}
