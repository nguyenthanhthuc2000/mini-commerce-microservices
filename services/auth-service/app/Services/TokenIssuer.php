<?php

declare(strict_types=1);

namespace App\Services;

use App\Models\User;
use Firebase\JWT\JWT;
use Illuminate\Support\Str;
use RuntimeException;

final class TokenIssuer
{
    public function issue(User $user): string
    {
        $now = now()->getTimestamp();

        return JWT::encode([
            'sub' => (string) $user->id,
            'iss' => config()->string('jwt.issuer'),
            'aud' => config()->string('jwt.audience'),
            'iat' => $now,
            'exp' => $now + $this->ttl(),
            'jti' => (string) Str::uuid(),
            'role' => $user->role->value,
        ], $this->privateKey(), 'RS256');
    }

    public function ttl(): int
    {
        return config()->integer('jwt.ttl_seconds');
    }

    private function privateKey(): string
    {
        $key = file_get_contents(config()->string('jwt.private_key_path'));
        if ($key === false) {
            throw new RuntimeException('The JWT private key cannot be read');
        }

        return $key;
    }
}
