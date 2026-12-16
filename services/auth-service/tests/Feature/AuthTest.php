<?php

declare(strict_types=1);

namespace Tests\Feature;

use App\Models\User;
use App\Services\TokenVerifier;
use Firebase\JWT\JWT;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\DB;
use PHPUnit\Framework\Attributes\DataProvider;
use Tests\TestCase;

final class AuthTest extends TestCase
{
    use RefreshDatabase;

    private const USER = ['name' => 'Demo User', 'email' => 'user@example.com', 'password' => 'password123'];

    public function test_register_creates_a_plain_user_and_normalizes_the_email(): void
    {
        $this->postJson('/api/auth/register', [
            ...self::USER, 'email' => ' User@Example.COM ', 'role' => 'ADMIN', 'status' => 'INACTIVE',
        ])->assertCreated()->assertExactJson(['data' => [
            'id' => User::query()->firstOrFail()->id, 'name' => 'Demo User', 'email' => 'user@example.com', 'role' => 'USER',
        ]]);

        $row = DB::table('users')->first();
        self::assertNotNull($row);
        self::assertSame('ACTIVE', $row->status);
        self::assertIsString($row->password);
        self::assertTrue(password_verify('password123', $row->password));
    }

    public function test_register_with_a_taken_email_returns_conflict(): void
    {
        $this->postJson('/api/auth/register', self::USER)->assertCreated();
        $this->postJson('/api/auth/register', [...self::USER, 'email' => 'USER@example.com'])
            ->assertConflict()->assertJsonPath('error.code', 'EMAIL_TAKEN');
        $this->assertDatabaseCount('users', 1);
    }

    /** @param array<string, mixed> $change */
    #[DataProvider('invalidRegistrations')]
    public function test_register_validation(array $change, string $field): void
    {
        $this->postJson('/api/auth/register', [...self::USER, ...$change])
            ->assertBadRequest()
            ->assertJsonPath('error.code', 'VALIDATION_ERROR')
            ->assertJsonStructure(['error' => ['message', 'details' => [$field]]]);
        $this->assertDatabaseCount('users', 0);
    }

    /** @return iterable<string, array{array<string, mixed>, string}> */
    public static function invalidRegistrations(): iterable
    {
        yield 'no name' => [['name' => ''], 'name'];
        yield 'long name' => [['name' => str_repeat('a', 151)], 'name'];
        yield 'bad email' => [['email' => 'nope'], 'email'];
        yield 'email is an array' => [['email' => ['a@example.com']], 'email'];
        yield 'short password' => [['password' => '1234567'], 'password'];
        yield 'password over 72 bytes' => [['password' => str_repeat('é', 37)], 'password'];
    }

    public function test_login_returns_a_token_with_exactly_the_documented_claims(): void
    {
        $this->postJson('/api/auth/register', self::USER);
        $response = $this->postJson('/api/auth/login', ['email' => ' USER@example.com', 'password' => 'password123'])
            ->assertOk()
            ->assertJsonPath('data.token_type', 'Bearer')
            ->assertJsonPath('data.expires_in', 3600)
            ->assertJsonPath('data.user.email', 'user@example.com');
        $token = $response->json('data.access_token');
        self::assertIsString($token);

        $claims = json_decode(JWT::urlsafeB64Decode(explode('.', $token)[1]), true, flags: JSON_THROW_ON_ERROR);
        self::assertIsArray($claims);
        self::assertEqualsCanonicalizing(['sub', 'iss', 'aud', 'iat', 'exp', 'jti', 'role'], array_keys($claims));
        self::assertSame((string) User::query()->firstOrFail()->id, $claims['sub']);
        self::assertSame(['auth-service', 'mini-commerce', 'USER'], [$claims['iss'], $claims['aud'], $claims['role']]);
        self::assertSame(3600, $claims['exp'] - $claims['iat']);

        $this->withToken($token)->getJson('/api/auth/me')->assertOk()->assertJsonPath('data.email', 'user@example.com');
    }

    public function test_every_login_failure_looks_the_same(): void
    {
        $this->postJson('/api/auth/register', self::USER);
        $wrongPassword = $this->postJson('/api/auth/login', ['email' => 'user@example.com', 'password' => 'wrong-password']);
        $unknownEmail = $this->postJson('/api/auth/login', ['email' => 'nobody@example.com', 'password' => 'password123']);
        User::query()->update(['status' => 'INACTIVE']);
        $inactive = $this->postJson('/api/auth/login', ['email' => 'user@example.com', 'password' => 'password123']);

        $wrongPassword->assertUnauthorized()->assertJsonPath('error.code', 'INVALID_CREDENTIALS');
        foreach ([$unknownEmail, $inactive] as $response) {
            $response->assertUnauthorized();
            self::assertSame($wrongPassword->json(), $response->json());
        }
    }

    /** @param array<string, mixed> $change */
    #[DataProvider('invalidTokens')]
    public function test_me_refuses_invalid_tokens(array $change): void
    {
        $this->postJson('/api/auth/register', self::USER);
        $claims = [
            'sub' => (string) User::query()->firstOrFail()->id, 'iss' => 'auth-service', 'aud' => 'mini-commerce',
            'exp' => time() + 60, 'role' => 'USER',
        ];
        $sign = static fn (array $claims): string => JWT::encode(array_filter($claims, static fn (mixed $v): bool => $v !== null), self::$privateKey, 'RS256');

        $this->withToken($sign($claims))->getJson('/api/auth/me')->assertOk();
        $this->withToken($sign([...$claims, ...$change]))->getJson('/api/auth/me')
            ->assertUnauthorized()->assertJsonPath('error.code', 'UNAUTHENTICATED');
    }

    /** @return iterable<string, array{array<string, mixed>}> */
    public static function invalidTokens(): iterable
    {
        yield 'expired' => [['exp' => time() - 60]];
        yield 'no expiry' => [['exp' => null]];
        yield 'wrong audience' => [['aud' => 'other']];
        yield 'wrong issuer' => [['iss' => 'other']];
        yield 'unknown user' => [['sub' => '999999']];
        yield 'bad subject' => [['sub' => 'abc']];
        yield 'no role' => [['role' => null]];
    }

    public function test_me_refuses_missing_tampered_and_symmetric_tokens(): void
    {
        $this->postJson('/api/auth/register', self::USER);
        $token = $this->postJson('/api/auth/login', self::USER)->json('data.access_token');
        self::assertIsString($token);
        [$header, , $signature] = explode('.', $token);
        $forged = JWT::urlsafeB64Encode((string) json_encode(['sub' => '1', 'role' => 'ADMIN', 'iss' => 'auth-service', 'aud' => 'mini-commerce', 'exp' => time() + 60]));

        $this->getJson('/api/auth/me')->assertUnauthorized();
        $this->withToken("{$header}.{$forged}.{$signature}")->getJson('/api/auth/me')->assertUnauthorized();
        $this->withToken(JWT::encode(['sub' => '1'], str_repeat('secret', 10), 'HS256'))->getJson('/api/auth/me')->assertUnauthorized();
    }

    public function test_login_is_limited_per_email(): void
    {
        config(['limits.login_per_email' => 3]);
        $attempt = fn (string $email) => $this->postJson('/api/auth/login', ['email' => $email, 'password' => 'wrong-password']);
        for ($i = 0; $i < 3; $i++) {
            $attempt('user@example.com')->assertUnauthorized();
        }
        $attempt(' USER@example.com')->assertTooManyRequests()
            ->assertJsonPath('error.code', 'TOO_MANY_REQUESTS')->assertHeader('Retry-After');
        $attempt('other@example.com')->assertUnauthorized();
    }

    public function test_login_is_limited_per_client_address_behind_the_gateway(): void
    {
        config(['limits.login_per_ip' => 2]);
        $attempt = fn (string $ip, string $email) => $this->postJson('/api/auth/login', ['email' => $email, 'password' => 'x'], ['X-Forwarded-For' => $ip]);
        $attempt('203.0.113.1', 'a@example.com')->assertUnauthorized();
        $attempt('203.0.113.1', 'b@example.com')->assertUnauthorized();
        $attempt('203.0.113.1', 'c@example.com')->assertTooManyRequests();
        $attempt('203.0.113.2', 'c@example.com')->assertUnauthorized();
    }

    public function test_seeder_and_load_test_tokens(): void
    {
        $this->seed();
        $this->seed();
        $this->assertDatabaseCount('users', 101);
        self::assertSame(0, Artisan::call('load-test:tokens'));
        $tokens = json_decode(Artisan::output(), true, flags: JSON_THROW_ON_ERROR);
        self::assertIsArray($tokens);
        self::assertCount(100, array_unique($tokens));
        foreach ($tokens as $token) {
            self::assertIsString($token);
            self::assertSame('USER', app(TokenVerifier::class)->verify($token)['role'] ?? null);
        }
        $this->postJson('/api/auth/login', ['email' => 'admin@example.com', 'password' => 'password123'])
            ->assertOk()->assertJsonPath('data.user.role', 'ADMIN');

        app()->detectEnvironment(static fn (): string => 'production');
        self::assertSame(1, Artisan::call('load-test:tokens'));
    }
}
