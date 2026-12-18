<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Inertia\Inertia;

/** Universal schema-driven CRUD controller. No per-resource controllers needed. */
class AdminController
{
    /** Inertia contract version shared with the UI (spec/inertia-contract.ts). */
    private const CONTRACT_VERSION = 1;

    public function __construct(private SchemaLoader $loader) {}

    /** Attach the contract version to every Inertia page payload. */
    private function shared(array $props): array
    {
        return ['contractVersion' => self::CONTRACT_VERSION] + $props;
    }

    private function resource(string $resource): array
    {
        return $this->loader->get($resource) ?? abort(404);
    }

    private function navigation(Request $r): array
    {
        return $this->loader->navigation('/admin', fn ($perm) => true);
    }

    /** Same check as PermissionMiddleware: a missing key is allowed, a declared key goes through Gate. */
    private function canManage(array $res): bool
    {
        return PermissionMiddleware::allows($res['permissions']['manage'] ?? null);
    }

    /** manage + October model* key, like the Go adapter's canCreate/canUpdate/canDelete. */
    private function canDo(array $res, string $action): bool
    {
        return $this->canManage($res)
            && PermissionMiddleware::allows($res['permissions']['model' . ucfirst($action)] ?? null);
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

        return Inertia::render('ResourceIndex', $this->shared([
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
            'canManage' => $this->canManage($res),
            'canCreate' => $this->canDo($res, 'create'),
            'canUpdate' => $this->canDo($res, 'update'),
            'canDelete' => $this->canDo($res, 'delete'),
        ]));
    }

    public function create(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        return Inertia::render('ResourceForm', $this->shared($this->formProps($r, $res, null, 'create', '/admin/' . $res['resource'], 'post')));
    }

    public function edit(Request $r, string $resource, string $id)
    {
        $res = $this->resource($resource);
        $table = $res['table']; // validated identifier
        $record = (array) (DB::selectOne("SELECT * FROM \"$table\" WHERE id = ? LIMIT 1", [$id]) ?? []);
        return Inertia::render('ResourceForm', $this->shared($this->formProps($r, $res, $record, 'edit', '/admin/' . $res['resource'] . '/' . $id, 'put')));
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
        $maxKb = max(1, (int) config('quaestor.uploads.max_kb', 10240));
        $mimes = array_values(array_filter((array) config('quaestor.uploads.mimes', []), 'is_string'));
        $rules = ['required', 'file', 'max:' . $maxKb];
        if ($mimes) {
            $rules[] = 'mimes:' . implode(',', $mimes);
        }
        $r->validate(['file' => $rules]);

        $disk = (string) $r->input('disk', config('quaestor.uploads.disk', 'public'));
        $disks = array_keys((array) config('filesystems.disks', []));
        if ($disks && ! in_array($disk, $disks, true)) {
            abort(422, 'Unknown upload disk.');
        }
        $path = $r->file('file')->store('admin', $disk);

        $payload = ['path' => $path, 'disk' => $disk];
        // Only public disks get a direct URL. A private disk path must be
        // streamed by the host app behind its own authorization.
        if ($disk === 'public' || config("filesystems.disks.$disk.visibility") === 'public') {
            $payload['url'] = \Storage::disk($disk)->url($path);
        }
        return response()->json($payload);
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
            'canManage' => $this->canManage($res),
            'canCreate' => $mode === 'create' && $this->canDo($res, 'create'),
            'canUpdate' => $mode === 'edit' && $this->canDo($res, 'update'),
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
