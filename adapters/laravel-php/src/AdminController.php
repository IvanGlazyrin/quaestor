<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Inertia\Inertia;

/** Universal schema-driven CRUD controller. No per-resource controllers needed. */
class AdminController
{
    public function __construct(private SchemaLoader $loader) {}

    /** Attach the contract version to every Inertia page payload. */
    private function shared(array $props): array
    {
        return Contract::props($props);
    }

    private function resource(string $resource): array
    {
        return $this->loader->get($resource) ?? abort(404);
    }

    /** Admin route prefix from config - never a hardcoded '/admin'. */
    private function baseUrl(): string
    {
        return QuaestorServiceProvider::baseUrl();
    }

    private function navigation(Request $r): array
    {
        // The real Gate decides visibility, the same check the middleware runs.
        return $this->loader->navigation($this->baseUrl(), fn ($perm) => PermissionMiddleware::allows($perm));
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
        // Request::query() can deliver arrays where scalars are expected;
        // parseListQuery casts, whitelists and caps every value.
        $raw = $r->query();
        $q = QueryBuilder::parseListQuery($res, is_array($raw) ? $raw : []);

        // The Laravel query builder owns SQL generation: the driver grammar
        // quotes identifiers and values stay bindings.
        $built = QueryBuilder::select($res, $q);
        $records = $built['rows']->get();
        $total = (int) $built['count']->count();

        $perPage = $q['perPage'];
        // Repeater/nested-form columns come back as JSON text; decode them so
        // the widgets receive arrays again. get() returns a Collection in
        // Laravel, so map it - array_map() would be a TypeError on a real app.
        $recordsArr = $records->map(fn ($x) => QueryBuilder::decodeRecord($res, (array) $x))->all();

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
            'baseUrl' => $this->baseUrl() . '/' . $res['resource'],
            'navigation' => $this->navigation($r),
            'permissions' => PermissionMiddleware::granted($res),
            'canManage' => $this->canManage($res),
            'canView' => PermissionMiddleware::allows($res['permissions']['view'] ?? null)
                && PermissionMiddleware::allows($res['permissions']['modelView'] ?? null),
            'canCreate' => $this->canDo($res, 'create'),
            'canUpdate' => $this->canDo($res, 'update'),
            'canDelete' => $this->canDo($res, 'delete'),
        ]));
    }

    public function create(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        return Inertia::render('ResourceForm', $this->shared($this->formProps($r, $res, null, 'create', $this->baseUrl() . '/' . $res['resource'], 'post')));
    }

    public function edit(Request $r, string $resource, string $id)
    {
        $res = $this->resource($resource);
        // Only schema columns: a table column the schema does not describe
        // (password, remember_token, ...) never reaches the form props.
        $record = DB::table($res['table'])
            ->select(QueryBuilder::selectColumns($res))
            ->where('id', $id)
            ->first();
        $record = QueryBuilder::decodeRecord($res, (array) ($record ?? []));
        return Inertia::render('ResourceForm', $this->shared($this->formProps($r, $res, $record, 'edit', $this->baseUrl() . '/' . $res['resource'] . '/' . $id, 'put')));
    }

    public function store(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        $data = $r->all();
        if ($errors = Validation::validate($res['form'] ?? null, $data, 'create')) {
            return back()->withErrors($errors)->withInput();
        }
        // Whitelisted columns only, and never an empty default of a field
        // the form cannot read back (password, hidden token, relation).
        $insert = QueryBuilder::writeValues($res, $data);
        unset($insert['id']);
        $table = $res['table'];
        DB::table($table)->insert($insert);
        return redirect($this->baseUrl() . '/' . $res['resource'])->with('success', $res['label'] . ': создано.');
    }

    public function update(Request $r, string $resource, string $id)
    {
        $res = $this->resource($resource);
        $data = $r->all();
        if ($errors = Validation::validate($res['form'] ?? null, $data, 'update', $id)) {
            return back()->withErrors($errors)->withInput();
        }
        // Whitelisted columns only, and never an empty default of a field
        // the form cannot read back: the untouched widget would erase the
        // stored secret or FK that edit() deliberately does not send.
        $update = QueryBuilder::writeValues($res, $data);
        unset($update['id']);
        $table = $res['table'];
        if ($update !== []) {
            DB::table($table)->where('id', $id)->update($update);
        }
        return redirect($this->baseUrl() . '/' . $res['resource'])->with('success', $res['label'] . ': сохранено.');
    }

    public function destroy(Request $r, string $resource, string $id)
    {
        $res = $this->resource($resource);
        DB::table($res['table'])->where('id', $id)->delete();
        return redirect($this->baseUrl() . '/' . $res['resource'])->with('success', $res['label'] . ': удалено.');
    }

    public function bulkDelete(Request $r, string $resource)
    {
        $res = $this->resource($resource);
        // ids come from the request: only scalars, never nested arrays.
        $raw = $r->input('ids', []);
        $ids = [];
        foreach (is_array($raw) ? $raw : [$raw] as $id) {
            if (is_scalar($id) && (string) $id !== '') {
                $ids[] = (string) $id;
            }
        }
        if ($ids) DB::table($res['table'])->whereIn('id', $ids)->delete();
        return redirect($this->baseUrl() . '/' . $res['resource'])->with('success', 'Удалено выбранное.');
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

        $requested = $r->input('disk');
        // A non-string disk (disk[]=..., disk=42) is a malformed request, not
        // "use the default"; silently switching disks would hide it.
        if ($requested !== null && ! is_string($requested)) {
            abort(422, 'Unknown upload disk.');
        }
        $disk = self::uploadDisk(
            $requested !== null && $requested !== '' ? $requested : config('quaestor.uploads.disk', 'public'),
            config('quaestor.uploads.disks'),
            array_keys((array) config('filesystems.disks', [])),
        );
        if ($disk === null) {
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

    /**
     * Resolve the upload disk. `quaestor.uploads.disks`:
     * - null: no allowlist, every configured filesystem disk is accepted
     *   (the previous behavior);
     * - list: only those disks - an empty list forbids every upload.
     * A non-string requested disk is rejected too. Null means "not allowed".
     *
     * @param array<int,mixed> $filesystemDisks
     */
    public static function uploadDisk(mixed $requested, mixed $allowed, array $filesystemDisks): ?string
    {
        if ($requested !== null && ! is_string($requested)) {
            return null;
        }
        $disk = is_string($requested) && $requested !== '' ? $requested : 'public';
        if ($allowed === null || ! is_array($allowed)) {
            return $filesystemDisks === [] || in_array($disk, $filesystemDisks, true) ? $disk : null;
        }
        $disks = array_values(array_filter($allowed, 'is_string'));
        return in_array($disk, $disks, true) ? $disk : null;
    }

    private function formProps(Request $r, array $res, ?array $record, string $mode, string $submitUrl, string $method): array
    {
        $props = [
            'resource' => $res,
            'mode' => $mode,
            'record' => $record,
            'submitUrl' => $submitUrl,
            'method' => $method,
            'baseUrl' => $this->baseUrl() . '/' . $res['resource'],
            'navigation' => $this->navigation($r),
            'permissions' => PermissionMiddleware::granted($res),
            'canManage' => $this->canManage($res),
            'canCreate' => $mode === 'create' && $this->canDo($res, 'create'),
            'canUpdate' => $mode === 'edit' && $this->canDo($res, 'update'),
        ];
        // Same as the Go adapter: a saved record preloads the data of every
        // RelationManager field, keyed by field name.
        if ($mode === 'edit' && is_array($record) && isset($record['id'])) {
            $props['relationManagers'] = $this->relationManagers($res, (string) $record['id']);
        }

        return $props;
    }

    /**
     * Preloaded RelationManager data (attached + available) for every
     * relation field of a saved record. Errors degrade to an empty
     * {attached, available} entry so the form page still renders (the Go
     * adapter does the same).
     *
     * @return array<string,array{attached:list<array<string,mixed>>,available:list<array{value:mixed,label:string}>}>
     */
    private function relationManagers(array $res, string $ownerId): array
    {
        $repo = new RelationRepository();
        $out = [];
        foreach (QueryBuilder::flattenFields($res['form'] ?? null) as $name => $field) {
            $manager = is_array($field) ? ($field['relationManager'] ?? null) : null;
            if (! is_array($manager) || $manager === []) {
                continue;
            }
            $related = null;
            $relatedName = $manager['resource'] ?? null;
            if (is_string($relatedName) && $relatedName !== '') {
                $related = $this->loader->get($relatedName);
            }
            $rc = new RelationContext($manager, $res, $ownerId, $related);
            try {
                $out[$name] = ['attached' => $repo->related($rc), 'available' => $repo->available($rc)];
            } catch (\Throwable) {
                $out[$name] = ['attached' => [], 'available' => []];
            }
        }

        return $out;
    }
}
