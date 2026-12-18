<?php

namespace Quaestor\LaravelPhp;

/**
 * Inertia contract shared with the UI. VERSION must match
 * `CONTRACT_VERSION` in spec/inertia-contract.ts and the Go adapter's
 * `ContractVersion`; the UI refuses to boot on a mismatch.
 */
final class Contract
{
    public const VERSION = 1;

    /** Attach the contract version to an Inertia page payload. */
    public static function props(array $props): array
    {
        return ['contractVersion' => self::VERSION] + $props;
    }
}
