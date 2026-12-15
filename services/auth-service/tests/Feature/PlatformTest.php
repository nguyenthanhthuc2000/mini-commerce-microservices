<?php

declare(strict_types=1);

namespace Tests\Feature;

use App\Logging\JsonLineFormatter;
use DateTimeImmutable;
use Illuminate\Support\Facades\Context;
use Illuminate\Support\Facades\Route;
use Monolog\Level;
use Monolog\LogRecord;
use RuntimeException;
use Tests\TestCase;

/** Behavior shared by every endpoint: error envelope, correlation id, logs, health. */
final class PlatformTest extends TestCase
{
    public function test_unknown_routes_and_methods_use_the_envelope(): void
    {
        $expected = ['error' => ['code' => 'NOT_FOUND', 'message' => 'Resource not found', 'details' => []]];
        $this->get('/api/nope')->assertNotFound()->assertExactJson($expected)->assertSee('"details":{}', false);
        $this->delete('/api/nope')->assertNotFound()->assertExactJson($expected);
        $this->delete('/health')->assertNotFound()->assertExactJson($expected);
    }

    public function test_unexpected_errors_do_not_leak_details(): void
    {
        config(['app.debug' => true]);
        Route::get('/api/boom', static fn () => throw new RuntimeException('secret detail'));
        $this->get('/api/boom')->assertInternalServerError()->assertJsonPath('error.code', 'INTERNAL_ERROR')->assertDontSee('secret');
    }

    public function test_correlation_id_is_kept_or_replaced(): void
    {
        $this->get('/health', ['X-Correlation-ID' => 'abc-1'])->assertOk()->assertHeader('X-Correlation-ID', 'abc-1');
        self::assertSame('abc-1', Context::get('correlation_id'));
        foreach (['bad id', str_repeat('a', 65), ''] as $invalid) {
            $id = $this->get('/health', ['X-Correlation-ID' => $invalid])->headers->get('X-Correlation-ID');
            self::assertMatchesRegularExpression('/\A[0-9a-f-]{36}\z/', (string) $id);
        }
        $this->get('/api/nope', ['X-Correlation-ID' => 'abc-2'])->assertHeader('X-Correlation-ID', 'abc-2');
    }

    public function test_log_lines_are_flat_json(): void
    {
        $line = (new JsonLineFormatter)->format(new LogRecord(
            new DateTimeImmutable, 'app', Level::Info, 'hello', ['order_id' => 5], ['correlation_id' => 'abc'],
        ));
        $fields = json_decode($line, true, flags: JSON_THROW_ON_ERROR);
        self::assertIsArray($fields);
        self::assertSame(['INFO', 'hello', 'abc', 5], [$fields['level'], $fields['msg'], $fields['correlation_id'], $fields['order_id']]);
    }

    public function test_ready_fails_without_a_database_while_health_stays_up(): void
    {
        $this->get('/ready')->assertOk();
        config(['database.connections.mysql.port' => '1']);
        app('db')->purge();
        $this->get('/ready')->assertServiceUnavailable();
        $this->get('/health')->assertOk();
    }
}
