<?php

declare(strict_types=1);

namespace App\Services;

use Closure;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Str;
use Throwable;

/**
 * Pages of the public product list. Every key contains the current generation, so a write makes all
 * pages unreachable by replacing it. A page loaded before a write but stored after it lands under the
 * old generation, where nobody reads it.
 *
 * The cache is optional: when Redis fails, reads go to the database and writes still succeed.
 */
final class ProductListCache
{
    /** Also the longest time a page can be stale, when Redis was unreachable during a write. */
    public const TTL_SECONDS = 60;

    private const GENERATION = 'product-list:generation';

    /**
     * @param  array<string, int|string|null>  $query  everything the page depends on
     * @param  Closure(): array<string, mixed>  $load
     * @return array<string, mixed>
     */
    public function remember(array $query, Closure $load): array
    {
        try {
            // Read before the database, see above
            $key = 'product-list:'.$this->generation().':'.hash('sha256', json_encode($query, JSON_THROW_ON_ERROR));
            /** @var array<string, mixed>|null $cached */
            $cached = Cache::get($key);
        } catch (Throwable $e) {
            Log::warning('product list cache: read failed, using the database', ['error' => $e->getMessage()]);

            return $load();
        }
        if ($cached !== null) {
            return $cached;
        }

        $page = $load();
        try {
            Cache::put($key, $page, self::TTL_SECONDS);
        } catch (Throwable $e) {
            Log::warning('product list cache: store failed', ['error' => $e->getMessage()]);
        }

        return $page;
    }

    /** Call after the write is committed. */
    public function invalidate(): void
    {
        try {
            Cache::forever(self::GENERATION, Str::uuid()->toString());
        } catch (Throwable $e) {
            Log::error('product list cache: invalidation failed, the list may be stale', [
                'max_seconds' => self::TTL_SECONDS, 'error' => $e->getMessage(),
            ]);
        }
    }

    private function generation(): string
    {
        $generation = Cache::get(self::GENERATION);
        if (! is_string($generation)) {
            // add() keeps the generation of a write or another reader that came first
            Cache::add(self::GENERATION, Str::uuid()->toString());
            $generation = Cache::get(self::GENERATION);
        }

        return is_string($generation) ? $generation : Str::uuid()->toString();
    }
}
