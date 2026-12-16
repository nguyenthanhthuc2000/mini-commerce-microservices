<?php

declare(strict_types=1);

namespace App\Services;

use Firebase\JWT\JWT;
use Firebase\JWT\Key;
use RuntimeException;
use stdClass;
use Throwable;

final class TokenVerifier
{
    /** @return array{user_id: int, role: string}|null null if the token is not valid */
    public function verify(string $token): ?array
    {
        $key = new Key($this->publicKey(), 'RS256');
        JWT::$leeway = config()->integer('jwt.leeway_seconds');
        try {
            $claims = JWT::decode($token, $key); // checks the signature, and exp if present
        } catch (Throwable) {
            return null;
        }

        return $this->caller($claims);
    }

    /** @return array{user_id: int, role: string}|null */
    private function caller(stdClass $claims): ?array
    {
        $subject = $claims->sub ?? null;
        $role = $claims->role ?? null;
        $valid = is_numeric($claims->exp ?? null)
            && ($claims->iss ?? null) === config()->string('jwt.issuer')
            && ($claims->aud ?? null) === config()->string('jwt.audience')
            && is_string($subject) && preg_match('/\A[1-9][0-9]{0,17}\z/', $subject) === 1
            && is_string($role);

        return $valid ? ['user_id' => (int) $subject, 'role' => $role] : null;
    }

    private function publicKey(): string
    {
        $key = file_get_contents(config()->string('jwt.public_key_path'));
        if ($key === false) {
            throw new RuntimeException('The JWT public key cannot be read');
        }

        return $key;
    }
}
