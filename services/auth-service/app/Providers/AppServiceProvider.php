<?php

declare(strict_types=1);

namespace App\Providers;

use App\Support\Email;
use Illuminate\Cache\RateLimiting\Limit;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\RateLimiter;
use Illuminate\Support\ServiceProvider;

final class AppServiceProvider extends ServiceProvider
{
    public function boot(): void
    {
        foreach (['login', 'register'] as $action) {
            RateLimiter::for($action, static function (Request $request) use ($action): array {
                $email = Email::normalize($request->input('email'));

                return [
                    Limit::perMinute(config()->integer("limits.{$action}_per_ip"))->by("{$action}:ip:{$request->ip()}"),
                    Limit::perMinute(config()->integer("limits.{$action}_per_email"))
                        ->by("{$action}:email:".hash('sha256', is_string($email) ? $email : '')),
                ];
            });
        }
    }
}
