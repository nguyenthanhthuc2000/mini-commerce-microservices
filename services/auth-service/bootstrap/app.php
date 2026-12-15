<?php

declare(strict_types=1);

use App\Exceptions\ErrorRenderer;
use App\Http\Middleware\Authenticate;
use App\Http\Middleware\CorrelationId;
use App\Http\Middleware\RequireRole;
use Illuminate\Database\QueryException;
use Illuminate\Foundation\Application;
use Illuminate\Foundation\Configuration\Exceptions;
use Illuminate\Foundation\Configuration\Middleware;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Route;

return Application::configure(basePath: dirname(__DIR__))
    ->withRouting(
        api: __DIR__.'/../routes/api.php',
        commands: __DIR__.'/../routes/console.php',
        then: static function (): void {
            Route::group([], base_path('routes/internal.php'));
        },
    )
    ->withMiddleware(static function (Middleware $middleware): void {
        $middleware->prepend(CorrelationId::class);
        // Only the gateway can reach this service, so the direct caller is always a trusted proxy.
        // Without this every client would share the gateway's IP address.
        $middleware->trustProxies(at: '*', headers: Request::HEADER_X_FORWARDED_FOR | Request::HEADER_X_FORWARDED_PROTO);
        $middleware->alias(['jwt' => Authenticate::class, 'role' => RequireRole::class]);
    })
    ->withExceptions(static function (Exceptions $exceptions): void {
        // The default message of a QueryException contains the bound values, such as password hashes
        $exceptions->report(static function (QueryException $e): false {
            Log::error('database query failed', ['sql' => $e->getSql(), 'error' => $e->getPrevious()?->getMessage()]);

            return false;
        });
        $exceptions->render(static fn (Throwable $e) => ErrorRenderer::render($e));
    })->create();
