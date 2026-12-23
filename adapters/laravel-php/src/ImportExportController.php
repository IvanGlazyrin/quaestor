<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Log;

/**
 * CSV import/export for list views, opt-in via `list.exportable` /
 * `list.importable` (the Go adapter's importexport.go).
 *
 * - GET  {resource}/export streams the current list selection
 *   (filters/search/sort) as UTF-8 CSV with a BOM, up to 10 000 rows.
 * - POST {resource}/import reads a CSV from the multipart field `file` or the
 *   raw body, whitelists the header against the writable form columns,
 *   validates each row with the form rules and inserts it. It answers
 *   `{imported, skipped, errors?}`.
 *
 * Formula-like cells are neutralized on export so a spreadsheet does not
 * execute them.
 */
class ImportExportController
{
    public const MAX_EXPORT_ROWS = 10000;
    public const MAX_IMPORT_ROWS = 10000;
    public const MAX_IMPORT_BYTES = 10 * 1024 * 1024;
    public const MAX_ERRORS = 20;

    public function __construct(private SchemaLoader $loader) {}

    public function export(Request $r, string $resource)
    {
        $res = $this->loader->get($resource);
        if ($res === null) {
            abort(404);
        }
        if (($res['list']['exportable'] ?? false) !== true) {
            abort(404);
        }

        // Same selection as the list page (search/sort/filters), but the whole
        // result up to the export cap instead of one page.
        $q = QueryBuilder::parseListQuery($res, is_array($r->query()) ? $r->query() : []);
        $q['page'] = 1;
        $q['perPage'] = self::MAX_EXPORT_ROWS;

        $built = QueryBuilder::select($res, $q, self::MAX_EXPORT_ROWS);
        $rows = $built['rows']->get()
            ->map(fn ($row) => QueryBuilder::decodeRecord($res, (array) $row))->all();

        $columns = self::exportColumns($res, $rows);
        $stream = fopen('php://temp', 'r+');
        // BOM keeps Excel from mangling UTF-8 values.
        fwrite($stream, "\xEF\xBB\xBF");
        fputcsv($stream, $columns, ',', '"', '\\');
        foreach ($rows as $row) {
            $record = [];
            foreach ($columns as $name) {
                $record[] = self::csvValue(self::rowValue($row, $name));
            }
            fputcsv($stream, $record, ',', '"', '\\');
        }
        rewind($stream);
        $csv = (string) stream_get_contents($stream);
        fclose($stream);

        $filename = sprintf('%s-%s.csv', $res['resource'], date('Ymd-His'));

        return response($csv, 200, [
            'Content-Type' => 'text/csv; charset=utf-8',
            'Content-Disposition' => 'attachment; filename="' . $filename . '"',
        ]);
    }

    public function import(Request $r, string $resource)
    {
        $res = $this->loader->get($resource);
        if ($res === null) {
            abort(404);
        }
        if (($res['list']['importable'] ?? false) !== true) {
            abort(404);
        }

        try {
            $content = self::importContent($r);
        } catch (RequestBodyException $e) {
            return response()->json(['imported' => 0, 'skipped' => 0, 'errors' => [$e->getMessage()]], $e->status);
        }

        $stream = fopen('php://temp', 'r+');
        fwrite($stream, $content);
        rewind($stream);

        $header = fgetcsv($stream, null, ',', '"', '\\');
        if ($header === false) {
            fclose($stream);

            return response()->json(['imported' => 0, 'skipped' => 0, 'errors' => ['empty CSV']], 400);
        }

        // Header columns are matched against the write whitelist (safeColumns),
        // so imported values are not silently dropped by the insert.
        $allowed = QueryBuilder::safeColumns($res);
        $index = [];
        foreach ($header as $i => $raw) {
            $name = trim((string) $raw);
            if ($i === 0) {
                $name = preg_replace('/^\xEF\xBB\xBF/', '', $name) ?? $name;
            }
            if (isset($allowed[$name])) {
                $index[$i] = $name;
            }
        }
        if ($index === []) {
            fclose($stream);

            return response()->json(['imported' => 0, 'skipped' => 0, 'errors' => ['no importable columns in CSV header']], 400);
        }

        $imported = 0;
        $skipped = 0;
        $errors = [];
        $rowNum = 1;
        $table = $res['table'];
        while (($row = fgetcsv($stream, null, ',', '"', '\\')) !== false) {
            $rowNum++;
            if ($rowNum - 1 > self::MAX_IMPORT_ROWS) {
                $errors = self::appendLimited($errors, 'row limit ' . self::MAX_IMPORT_ROWS . ' reached');
                break;
            }
            // A blank line is not a record (Go's encoding/csv skips it too).
            if ($row === [null]) {
                continue;
            }
            $data = [];
            foreach ($index as $i => $name) {
                if (isset($row[$i]) && $row[$i] !== '') {
                    $data[$name] = $row[$i];
                }
            }
            if ($data === []) {
                $skipped++;
                continue;
            }
            $validation = Validation::validate($res['form'] ?? null, $data, 'create');
            if ($validation !== []) {
                $skipped++;
                $errors = self::appendLimited($errors, sprintf('row %d: %s', $rowNum, self::validationMessage($validation)));
                continue;
            }
            try {
                $insert = QueryBuilder::writeValues($res, $data);
                unset($insert['id']);
                if ($insert === []) {
                    $skipped++;
                    $errors = self::appendLimited($errors, sprintf('row %d: nothing to insert', $rowNum));
                    continue;
                }
                DB::table($table)->insert($insert);
                $imported++;
            } catch (\Throwable $e) {
                // Never echo SQL/bindings back: the row message is generic,
                // the details go to the log.
                Log::warning('quaestor import row failed', ['resource' => $resource, 'row' => $rowNum, 'error' => $e->getMessage()]);
                $skipped++;
                $errors = self::appendLimited($errors, sprintf('row %d: save failed', $rowNum));
            }
        }
        fclose($stream);

        $result = ['imported' => $imported, 'skipped' => $skipped];
        if ($errors !== []) {
            $result['errors'] = $errors;
        }

        return response()->json($result);
    }

    /**
     * The CSV source: a multipart `file` upload or the raw request body.
     * Both are size-capped (10 MiB) before parsing.
     *
     * @throws RequestBodyException 400 for an unusable upload, 413 when too large
     */
    private static function importContent(Request $r): string
    {
        $declared = $r->header('Content-Length');
        if (is_numeric($declared) && (float) $declared > self::MAX_IMPORT_BYTES) {
            throw new RequestBodyException(413, 'request body too large');
        }

        if ($r->files->count() > 0) {
            $file = $r->file('file');
            if ($file === null || ! $file->isValid()) {
                throw new RequestBodyException(400, 'file: invalid upload');
            }
            if ((int) $file->getSize() > self::MAX_IMPORT_BYTES) {
                throw new RequestBodyException(413, 'request body too large');
            }

            return (string) $file->get();
        }

        $content = $r->getContent();
        if (strlen($content) > self::MAX_IMPORT_BYTES) {
            throw new RequestBodyException(413, 'request body too large');
        }

        return $content;
    }

    /**
     * Export columns: declared visible list columns, then the sorted keys of
     * the first row when none are declared (the Go adapter's exportColumns).
     *
     * @param list<array<string,mixed>> $rows
     * @return list<string>
     */
    private static function exportColumns(array $res, array $rows): array
    {
        $cols = [];
        $seen = [];
        foreach ($res['list']['columns'] ?? [] as $column) {
            $name = is_array($column) ? ($column['name'] ?? null) : $column;
            if (! is_string($name) || $name === '' || isset($seen[$name])) {
                continue;
            }
            if (is_array($column) && ($column['invisible'] ?? false)) {
                continue;
            }
            $seen[$name] = true;
            $cols[] = $name;
        }
        if ($cols === [] && $rows !== []) {
            $cols = array_keys($rows[0]);
            sort($cols);
        }

        return $cols;
    }

    /** Resolve a dot-path against a record map. */
    private static function rowValue(array $row, string $path): mixed
    {
        $current = $row;
        foreach (explode('.', $path) as $part) {
            if (! is_array($current) || ! array_key_exists($part, $current)) {
                return null;
            }
            $current = $current[$part];
        }

        return $current;
    }

    /** One CSV cell: scalars plain, structured values as JSON, formulas neutralized. */
    private static function csvValue(mixed $value): string
    {
        if ($value === null) {
            return '';
        }
        if (is_bool($value)) {
            return $value ? '1' : '0';
        }
        if ($value instanceof \DateTimeInterface) {
            return self::csvSafe($value->format(\DateTimeInterface::RFC3339));
        }
        if (is_array($value) || is_object($value)) {
            $json = json_encode($value);

            return self::csvSafe(is_string($json) ? $json : '');
        }

        return self::csvSafe((string) $value);
    }

    /**
     * Neutralize spreadsheet formula injection: `=`, `+`, `@`, `|`, `%` (and
     * tab/CR prefixes) get a leading apostrophe; `-` only when the value is not
     * a number. Excel/Sheets ignore leading whitespace and BOM before a
     * formula, so the first meaningful character is probed but the original
     * value is prefixed.
     */
    public static function csvSafe(string $s): string
    {
        if ($s === '') {
            return $s;
        }
        if ($s[0] === "\t" || $s[0] === "\r") {
            return "'" . $s;
        }
        $probe = ltrim($s, " \t\r\n\xEF\xBB\xBF\x00");
        if ($probe === '') {
            return $s;
        }
        switch ($probe[0]) {
            case '=':
            case '+':
            case '@':
            case '|':
            case '%':
                return "'" . $s;
            case '-':
                if (! is_numeric(trim($probe))) {
                    return "'" . $s;
                }
        }

        return $s;
    }

    /**
     * Format validation errors as `field: message, message; field: ...`, the
     * Go adapter's validationMessage.
     *
     * @param array<string,array<int,string>> $errors
     */
    private static function validationMessage(array $errors): string
    {
        $keys = array_keys($errors);
        sort($keys);
        $parts = [];
        foreach ($keys as $key) {
            $parts[] = $key . ': ' . implode(', ', $errors[$key]);
        }

        return implode('; ', $parts);
    }

    /**
     * @param list<string> $list
     * @return list<string>
     */
    private static function appendLimited(array $list, string $item): array
    {
        if (count($list) >= self::MAX_ERRORS) {
            return $list;
        }
        $list[] = $item;

        return $list;
    }
}
