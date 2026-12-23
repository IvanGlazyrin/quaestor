<?php

namespace Quaestor\LaravelPhp;

/**
 * One RelationManager instance for an owner record plus the paging/search
 * controls of the current request (mirrors the Go adapter's RelationContext).
 */
final class RelationContext
{
    /** Default page size of relation reads. */
    public const DEFAULT_LIMIT = 50;

    /** Upper bound for perPage coming from the HTTP query. */
    public const MAX_LIMIT = 200;

    public function __construct(
        /** Normalized relationManager schema (camelCase keys from YAML). */
        public readonly array $manager,
        /** Owner resource schema. */
        public readonly array $owner,
        public readonly string $ownerId,
        /** Schema of the related resource when its `resource` name resolves. */
        public readonly ?array $related = null,
        public int $limit = self::DEFAULT_LIMIT,
        public int $offset = 0,
        public string $search = '',
        /** Disables paging for internal reads that must see every row. */
        public bool $allRows = false,
    ) {}

    /**
     * Effective LIMIT/OFFSET. `0` means the query stays unpaged (internal full
     * reads only): limit <= 0 falls back to the default and is capped.
     *
     * @return array{0:int,1:int}
     */
    public function page(): array
    {
        if ($this->allRows) {
            return [0, 0];
        }
        $limit = $this->limit > 0 ? $this->limit : self::DEFAULT_LIMIT;
        $limit = min($limit, self::MAX_LIMIT);

        return [$limit, max(0, $this->offset)];
    }
}
