<?php

declare(strict_types=1);

namespace App\Support;

final class Email
{
    /** Trims and lowercases a string; anything else is left for validation to refuse. */
    public static function normalize(mixed $email): mixed
    {
        return is_string($email) ? mb_strtolower(mb_trim($email)) : $email;
    }
}
