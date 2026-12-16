<?php

declare(strict_types=1);

namespace App\Http\Middleware;

use Closure;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Context;
use Illuminate\Support\Str;
use Symfony\Component\HttpFoundation\Response;

/** Adds the correlation id to every log line and to the response. */
final class CorrelationId
{
    private const HEADER = 'X-Correlation-ID';

    /** @param Closure(Request): Response $next */
    public function handle(Request $request, Closure $next): Response
    {
        $id = $request->headers->get(self::HEADER, '');
        // Same format as the gateway
        if ($id === null || preg_match('/\A[A-Za-z0-9._-]{1,64}\z/', $id) !== 1) {
            $id = (string) Str::uuid();
        }
        Context::add('correlation_id', $id);

        $response = $next($request);
        $response->headers->set(self::HEADER, $id);

        return $response;
    }
}
