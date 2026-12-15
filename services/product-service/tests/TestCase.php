<?php

declare(strict_types=1);

namespace Tests;

use Firebase\JWT\JWT;
use Illuminate\Foundation\Testing\TestCase as BaseTestCase;
use RuntimeException;

abstract class TestCase extends BaseTestCase
{
    private static string $privateKey = '';

    private static string $keyDirectory = '';

    protected function setUp(): void
    {
        parent::setUp();
        if (self::$keyDirectory === '') {
            self::generateKeys();
        }
        config([
            'jwt.public_key_path' => self::$keyDirectory.'/public.pem',
        ]);
    }

    /** @param array<string, mixed> $claims overrides, for example to build an invalid token */
    protected function token(string $role, array $claims = []): string
    {
        return JWT::encode([
            'sub' => '1', 'iss' => 'auth-service', 'aud' => 'mini-commerce', 'exp' => time() + 60, 'role' => $role, ...$claims,
        ], self::$privateKey, 'RS256');
    }

    /** A throwaway key pair per test run; nothing secret is ever committed. */
    private static function generateKeys(): void
    {
        $directory = sys_get_temp_dir().'/jwt-test-'.bin2hex(random_bytes(8));
        mkdir($directory, 0o700);
        register_shutdown_function(static function () use ($directory): void {
            unlink($directory.'/public.pem');
            rmdir($directory);
        });
        $key = openssl_pkey_new(['private_key_bits' => 2048, 'private_key_type' => OPENSSL_KEYTYPE_RSA]);
        if ($key === false || ! openssl_pkey_export($key, $private) || ! is_string($private)) {
            throw new RuntimeException('Cannot generate a test key');
        }
        $details = openssl_pkey_get_details($key);
        file_put_contents($directory.'/public.pem', $details === false ? '' : $details['key']);
        self::$privateKey = $private;
        self::$keyDirectory = $directory;
    }
}
