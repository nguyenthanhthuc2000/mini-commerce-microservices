<?php

declare(strict_types=1);

namespace App\Http\Middleware;

use App\Exceptions\ApiException;
use App\Services\TokenVerifier;
use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

/** Requires a valid token and stores the caller as the request attributes user_id and role. */
final class Authenticate
{
    public function __construct(private readonly TokenVerifier $tokens) {}

    /** @param Closure(Request): Response $next */
    public function handle(Request $request, Closure $next): Response
    {
        $token = $request->bearerToken();
        $caller = $token === null ? null : $this->tokens->verify($token);
        if ($caller === null) {
            throw ApiException::unauthenticated();
        }
        $request->attributes->set('user_id', $caller['user_id']);
        $request->attributes->set('role', $caller['role']);

        return $next($request);
    }
}
