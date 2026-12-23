<?php

namespace Quaestor\LaravelPhp;

/** A request body Laravel could not deliver as a data map (400) or too large (413). */
class RequestBodyException extends \RuntimeException
{
    public function __construct(public readonly int $status, string $message)
    {
        parent::__construct($message);
    }
}
