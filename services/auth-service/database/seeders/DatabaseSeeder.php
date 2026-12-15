<?php

declare(strict_types=1);

namespace Database\Seeders;

use App\Enums\Role;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Hash;
use RuntimeException;

/** 1 admin and 100 users with a known password. Running it again changes nothing. */
final class DatabaseSeeder extends Seeder
{
    public const PASSWORD = 'password123';

    public function run(): void
    {
        if (! app()->environment('local', 'testing')) {
            throw new RuntimeException('Demo accounts have a known password and must not exist outside local and testing.');
        }
        $password = Hash::make(self::PASSWORD); // hashed once: bcrypt is slow
        $rows = [$this->row('Demo Admin', 'admin@example.com', Role::Admin, $password)];
        for ($i = 1; $i <= 100; $i++) {
            $rows[] = $this->row("Demo User {$i}", "user{$i}@example.com", Role::User, $password);
        }
        DB::table('users')->insertOrIgnore($rows);
    }

    /** @return array<string, mixed> */
    private function row(string $name, string $email, Role $role, string $password): array
    {
        return [
            'name' => $name, 'email' => $email, 'password' => $password, 'role' => $role->value,
            'status' => 'ACTIVE', 'created_at' => now(), 'updated_at' => now(),
        ];
    }
}
