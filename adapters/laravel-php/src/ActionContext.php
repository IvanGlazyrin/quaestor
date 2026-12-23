<?php

namespace Quaestor\LaravelPhp;

use Illuminate\Http\Request;

/**
 * What an October-style action handler receives (the Go adapter's
 * ActionContext): the resolved resource schema, the record id from the path,
 * the decoded request body and the request itself. The record was found
 * before the handler ran, so it is passed along instead of queried again.
 */
final class ActionContext
{
    /**
     * @param array<string,mixed> $resource
     * @param array<string,mixed> $data
     * @param array<string,mixed> $record
     */
    public function __construct(
        public readonly array $resource,
        public readonly string $id,
        public readonly array $data,
        public readonly Request $request,
        public readonly array $record = [],
    ) {}
}
