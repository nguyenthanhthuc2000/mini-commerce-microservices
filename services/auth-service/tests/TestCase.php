<?php

declare(strict_types=1);

namespace Tests;

use Illuminate\Foundation\Testing\TestCase as BaseTestCase;
use RuntimeException;

abstract class TestCase extends BaseTestCase
{
    protected static string $privateKey = '';

    private static string $keyDirectory = '';

    protected function setUp(): void
    {
        parent::setUp();
        if (self::$keyDirectory === '') {
            self::generateKeys();
        }
        config([
            'jwt.private_key_path' => self::$keyDirectory.'/private.pem',
            'jwt.public_key_path' => self::$keyDirectory.'/public.pem',
        ]);
    }

    /** A throwaway key pair per test run; nothing secret is ever committed. */
    private static function generateKeys(): void
    {
        $directory = sys_get_temp_dir().'/jwt-test-'.bin2hex(random_bytes(8));
        mkdir($directory, 0o700);
        register_shutdown_function(static function () use ($directory): void {
            unlink($directory.'/private.pem');
            unlink($directory.'/public.pem');
            rmdir($directory);
        });
        $key = openssl_pkey_new(['private_key_bits' => 2048, 'private_key_type' => OPENSSL_KEYTYPE_RSA]);
        if ($key === false || ! openssl_pkey_export($key, $private) || ! is_string($private)) {
            throw new RuntimeException('Cannot generate a test key');
        }
        $details = openssl_pkey_get_details($key);
        file_put_contents($directory.'/private.pem', $private);
        file_put_contents($directory.'/public.pem', $details === false ? '' : $details['key']);
        self::$privateKey = $private;
        self::$keyDirectory = $directory;
    }
}
