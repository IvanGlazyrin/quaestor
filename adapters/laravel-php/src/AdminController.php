<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Inertia\Inertia;

/** Universal schema-driven CRUD controller. No per-resource controllers needed. */
class AdminController
{
    public function __construct(private SchemaLoader $loader) {}

    private function resource(string $resource): array
    {
        return $this->loader->get($resource) ?? abort(404);
    }

    private function navigation(Request $r): array
    {
        return $this->loader->navigation('/admin', fn ($perm) => true);
    }

    public function index(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        $list = $res['list'] ?? [];
        $q = [
            'page' => max(1, (int) $r->query('page', 1)),
            'perPage' => max(1, (int) $r->query('perPage', $list['perPage'] ?? 15)),
            'sort' => $r->query('sort', $list['defaultSort']['field'] ?? null),
            'dir' => in_array($r->query('dir'), ['asc', 'desc'], true) ? $r->query('dir') : ($list['defaultSort']['dir'] ?? 'asc'),
            'search' => $r->query('search', ''),
            'filters' => $this->safeFilters($r, $list['filters'] ?? []),
        ];

        $built = QueryBuilder::select($res, $q);
        $records = DB::select($built['sql'], $built['bindings']);
        $total = (int) (DB::selectOne($built['countSql'], $built['countBindings'])->{'count'} ?? DB::selectOne($built['countSql'], $built['countBindings'])->{'COUNT(*)'} ?? 0);

        $perPage = $q['perPage'];
        $recordsArr = array_map(fn ($x) => (array) $x, $records);

        return Inertia::render('ResourceIndex', [
            'resource' => $res,
            'records' => [
                'data' => $recordsArr,
                'total' => $total,
                'perPage' => $perPage,
                'currentPage' => $q['page'],
                'lastPage' => max(1, (int) ceil($total / max(1, $perPage))),
                'from' => $total ? (($q['page'] - 1) * $perPage + 1) : 0,
                'to' => min($total, $q['page'] * $perPage),
            ],
            'query' => $q,
            'baseUrl' => '/admin/' . $res['resource'],
            'navigation' => $this->navigation($r),
            'canManage' => true,
        ]);
    }

    public function create(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        return Inertia::render('ResourceForm', $this->formProps($r, $res, null, 'create', '/admin/' . $res['resource'], 'post'));
    }

    public function edit(Request $r, string $resource, string $id)
    {
        $res = $this->resource($resource);
        $table = $res['table']; // validated identifier
        $record = (array) (DB::selectOne("SELECT * FROM \"$table\" WHERE id = ? LIMIT 1", [$id]) ?? []);
        return Inertia::render('ResourceForm', $this->formProps($r, $res, $record, 'edit', '/admin/' . $res['resource'] . '/' . $id, 'put'));
    }

    public function store(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        $data = $r->all();
        if ($errors = Validation::validate($res['form'] ?? null, $data)) {
            return back()->withErrors($errors)->withInput();
        }
        $cols = QueryBuilder::safeColumns($res);
        $insert = array_intersect_key($data, $cols);
        unset($insert['id']);
        $table = $res['table'];
        DB::table($table)->insert($insert);
        return redirect('/admin/' . $res['resource'])->with('success', $res['label'] . ': создано.');
    }

    public function update(Request $r, string $resource, string $id)
    {
        $res = $this->resource($resource);
        $data = $r->all();
        if ($errors = Validation::validate($res['form'] ?? null, $data)) {
            return back()->withErrors($errors)->withInput();
        }
        $cols = QueryBuilder::safeColumns($res);
        $update = array_intersect_key($data, $cols);
        unset($update['id']);
        $table = $res['table'];
        DB::table($table)->where('id', $id)->update($update);
        return redirect('/admin/' . $res['resource'])->with('success', $res['label'] . ': сохранено.');
    }

    public function destroy(Request $r, string $resource, string $id)
    {
        $res = $this->resource($resource);
        DB::table($res['table'])->where('id', $id)->delete();
        return redirect('/admin/' . $res['resource'])->with('success', $res['label'] . ': удалено.');
    }

    public function bulkDelete(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        $ids = array_filter(array_map('strval', (array) $r->input('ids', [])));
        if ($ids) DB::table($res['table'])->whereIn('id', $ids)->delete();
        return redirect('/admin/' . $res['resource'])->with('success', 'Удалено выбранное.');
    }

    public function upload(Request $r)
    {
        $r->validate(['file' => 'required|file']);
        $path = $r->file('file')->store('admin', $r->input('disk', 'public'));
        return response()->json(['url' => \Storage::url($path), 'path' => $path]);
    }

    private function formProps(Request $r, array $res, ?array $record, string $mode, string $submitUrl, string $method): array
    {
        return [
            'resource' => $res,
            'mode' => $mode,
            'record' => $record,
            'submitUrl' => $submitUrl,
            'method' => $method,
            'baseUrl' => '/admin/' . $res['resource'],
            'navigation' => $this->navigation($r),
            'canManage' => true,
        ];
    }

    private function safeFilters(Request $r, array $filters): array
    {
        $allowed = array_column($filters, 'name');
        $out = [];
        foreach ((array) $r->query('filters', []) as $k => $v) {
            if (in_array($k, $allowed, true) && $v !== null && $v !== '') $out[$k] = $v;
        }
        return $out;
    }
}
