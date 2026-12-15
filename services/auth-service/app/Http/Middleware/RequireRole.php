<?php

declare(strict_types=1);

namespace App\Http\Middleware;

use App\Exceptions\ApiException;
use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

/** Use after the jwt middleware, for example: role:ADMIN. */
final class RequireRole
{
    /** @param Closure(Request): Response $next */
    public function handle(Request $request, Closure $next, string $role): Response
    {
        if ($request->attributes->get('role') !== $role) {
            throw ApiException::forbidden();
        }

        return $next($request);
    }
}
