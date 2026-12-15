<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Enums\Role;
use App\Models\User;
use App\Services\TokenIssuer;
use Illuminate\Console\Command;

final class LoadTestTokens extends Command
{
    protected $signature = 'load-test:tokens';

    protected $description = 'Print a JSON array with one access token per demo user, for k6 (local only)';

    public function handle(TokenIssuer $tokens): int
    {
        if (! app()->environment('local', 'testing')) {
            $this->error('This command only runs in the local and testing environments.');

            return self::FAILURE;
        }
        $users = User::query()->where('role', Role::User)->where('email', 'like', 'user%@example.com')->oldest('id')->get();
        if ($users->isEmpty()) {
            $this->error('There are no demo users, run: php artisan db:seed');

            return self::FAILURE;
        }
        $this->line($users->map(static fn (User $user): string => $tokens->issue($user))->values()->toJson());

        return self::SUCCESS;
    }
}
