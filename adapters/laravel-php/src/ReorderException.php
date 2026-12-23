<?php

namespace Quaestor\LaravelPhp;

/** A rejected reorder request: carries the HTTP status (400 or 404). */
class ReorderException extends \RuntimeException
{
    public function __construct(public readonly int $status, string $message)
    {
        parent::__construct($message);
    }
}
