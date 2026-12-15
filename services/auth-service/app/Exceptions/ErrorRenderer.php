<?php

declare(strict_types=1);

namespace App\Exceptions;

use Illuminate\Http\Exceptions\ThrottleRequestsException;
use Illuminate\Http\JsonResponse;
use Illuminate\Validation\ValidationException;
use Symfony\Component\HttpKernel\Exception\HttpExceptionInterface;
use Throwable;

/** The only place that turns exceptions into the error envelope. */
final class ErrorRenderer
{
    public static function render(Throwable $e): JsonResponse
    {
        if ($e instanceof ApiException) {
            return self::envelope($e->status, $e->errorCode, $e->getMessage());
        }
        if ($e instanceof ValidationException) {
            return self::envelope(400, 'VALIDATION_ERROR', 'The request is invalid', $e->errors());
        }
        if ($e instanceof ThrottleRequestsException) {
            return self::envelope(429, 'TOO_MANY_REQUESTS', 'Too many attempts, please try again later')
                ->withHeaders(array_intersect_key($e->getHeaders(), ['Retry-After' => true]));
        }

        // Models that do not exist arrive here as a 404 as well
        return match ($e instanceof HttpExceptionInterface ? $e->getStatusCode() : 500) {
            404, 405 => self::envelope(404, 'NOT_FOUND', 'Resource not found'),
            400, 413, 415 => self::envelope(400, 'VALIDATION_ERROR', 'The request is invalid'),
            default => self::envelope(500, 'INTERNAL_ERROR', 'Unexpected error'),
        };
    }

    /** @param array<string, mixed> $details */
    private static function envelope(int $status, string $code, string $message, array $details = []): JsonResponse
    {
        return new JsonResponse(
            ['error' => ['code' => $code, 'message' => $message, 'details' => (object) $details]],
            $status,
        );
    }
}
