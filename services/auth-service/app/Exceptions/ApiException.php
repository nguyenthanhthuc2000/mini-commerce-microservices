<?php

declare(strict_types=1);

namespace App\Exceptions;

use RuntimeException;

/** An expected failure that maps to an error code in docs/api-contracts.md §1.5. */
final class ApiException extends RuntimeException
{
    private function __construct(
        public readonly int $status,
        public readonly string $errorCode,
        string $message,
    ) {
        parent::__construct($message);
    }

    public static function unauthenticated(): self
    {
        return new self(401, 'UNAUTHENTICATED', 'A valid access token is required');
    }

    public static function forbidden(): self
    {
        return new self(403, 'FORBIDDEN', 'You are not allowed to do this');
    }

    public static function invalidCredentials(): self
    {
        return new self(401, 'INVALID_CREDENTIALS', 'Email or password is incorrect');
    }

    public static function emailTaken(): self
    {
        return new self(409, 'EMAIL_TAKEN', 'This email is already registered');
    }

    /** Expected failures are not errors of the service, so they are not logged. */
    public function report(): bool
    {
        return true;
    }
}
