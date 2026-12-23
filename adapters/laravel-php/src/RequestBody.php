<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;

/**
 * Strict request-body decoding for the JSON endpoints (reorder, actions),
 * mirroring the Go adapter's readBodyData:
 *
 * - a JSON content type (or a body that looks like JSON) is decoded as an
 *   object; a malformed body or a JSON array is an error instead of silently
 *   becoming an empty map;
 * - an empty JSON body is an empty object;
 * - url-encoded forms keep Laravel's parsed input (body fields merged with the
 *   query string, like http.Request.ParseForm in Go).
 *
 * Bodies over the limit are rejected before decoding.
 */
final class RequestBody
{
    /** Same cap as the Go adapter's maxBodyBytes (8 MiB). */
    public const MAX_BYTES = 8 * 1024 * 1024;

    /**
     * @return array<string,mixed>
     *
     * @throws RequestBodyException 400 for an invalid JSON body, 413 when too large
     */
    public static function map(Request $r, int $max = self::MAX_BYTES): array
    {
        $content = $r->getContent();
        if (strlen($content) > $max) {
            throw new RequestBodyException(413, 'request body too large');
        }

        $contentType = (string) $r->header('Content-Type');
        $trimmed = ltrim($content);
        $isForm = str_contains($contentType, 'application/x-www-form-urlencoded')
            || str_contains($contentType, 'multipart/form-data');
        $looksLikeJson = $trimmed !== '' && $trimmed[0] === '{';

        if (! $isForm && (str_contains($contentType, 'application/json') || $looksLikeJson)) {
            if ($trimmed === '') {
                return [];
            }
            // Only an object is a data map. An empty array (Laravel's
            // postJson sends [] for "no data") and a literal null are accepted
            // as an empty object; any other array or scalar is not.
            if ($trimmed === '[]' || $trimmed === 'null') {
                return [];
            }
            if ($trimmed[0] !== '{') {
                throw new RequestBodyException(400, 'invalid JSON body');
            }
            $decoded = json_decode($content, true);
            if (json_last_error() !== JSON_ERROR_NONE || ! is_array($decoded)) {
                throw new RequestBodyException(400, 'invalid JSON body');
            }

            return $decoded;
        }

        // Form fields (body wins over query, like ParseForm) without files.
        return $r->input();
    }
}
