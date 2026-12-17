<?php

declare(strict_types=1);

namespace Tests\Feature;

use App\Enums\ProductStatus;
use App\Models\Category;
use App\Models\Product;
use App\Services\ProductListCache;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Tests\TestCase;

final class ProductListCacheTest extends TestCase
{
    use RefreshDatabase;

    public function test_the_same_list_is_read_from_the_database_once(): void
    {
        $this->product();
        $first = $this->getJson('/api/products')->assertOk()->assertJsonPath('meta.total', 1)->json();
        DB::enableQueryLog();
        // Spelling out the defaults is the same list
        foreach (['', '?page=1&per_page=20', '?search='] as $query) {
            self::assertSame($first, $this->getJson("/api/products{$query}")->assertOk()->json());
        }
        self::assertCount(0, DB::getQueryLog());
    }

    public function test_different_parameters_are_different_lists(): void
    {
        $this->product();
        $this->getJson('/api/products')->assertJsonPath('meta.total', 1);
        $this->getJson('/api/products?search=other')->assertJsonPath('meta.total', 0);
        $this->getJson('/api/products?category_id=999999')->assertJsonPath('meta.total', 0);
        $this->getJson('/api/products?page=2')->assertJsonPath('data', []);
        $this->getJson('/api/products?per_page=5')->assertJsonPath('meta.per_page', 5);
    }

    public function test_every_write_shows_in_the_list_at_once(): void
    {
        $product = $this->product();
        $fields = ['category_id' => $product->category_id, 'name' => 'Renamed', 'price' => 5];
        $this->getJson('/api/products')->assertJsonPath('meta.total', 1);

        $this->asAdmin()->putJson("/api/products/{$product->id}", $fields)->assertOk();
        $this->getJson('/api/products')->assertJsonPath('data.0.name', 'Renamed')->assertJsonPath('data.0.price', 5);

        $this->asAdmin()->postJson('/api/products', [...$fields, 'sku' => 'SKU-2'])->assertCreated();
        $this->getJson('/api/products')->assertJsonPath('meta.total', 2);

        $this->asAdmin()->deleteJson("/api/products/{$product->id}")->assertOk();
        $this->getJson('/api/products')->assertJsonPath('meta.total', 1);

        $this->seed();
        self::assertGreaterThan(5, $this->getJson('/api/products')->json('meta.total'));
    }

    public function test_a_page_loaded_before_a_write_is_not_served_after_it(): void
    {
        $cache = app(ProductListCache::class);
        $cache->remember(['page' => 1], static function () use ($cache): array {
            $cache->invalidate(); // a write commits while this reader still holds the old rows

            return ['data' => 'old'];
        });
        self::assertSame(['data' => 'new'], $cache->remember(['page' => 1], static fn (): array => ['data' => 'new']));
    }

    public function test_internal_lookup_and_admin_list_are_never_cached(): void
    {
        $product = $this->product();
        $read = fn (): array => [
            $this->getJson("/internal/products?ids={$product->id}")->json('data.0.price'),
            $this->asAdmin()->getJson('/api/admin/products')->json('data.0.price'),
        ];
        self::assertSame([1000, 1000], $read());
        DB::table('products')->update(['price' => 7]); // behind the back of the cache
        self::assertSame([7, 7], $read());
    }

    public function test_reads_and_writes_work_without_redis(): void
    {
        $product = $this->product();
        config(['cache.default' => 'redis', 'database.redis.cache.port' => '1']);
        $this->getJson('/api/products')->assertOk()->assertJsonPath('meta.total', 1);
        $this->asAdmin()->deleteJson("/api/products/{$product->id}")->assertOk();
        $this->getJson('/api/products')->assertOk()->assertJsonPath('meta.total', 0);
        $this->get('/ready')->assertOk();
    }

    private function product(): Product
    {
        $category = Category::query()->create(['name' => 'Phones', 'slug' => 'phones']);

        return Product::query()->create([
            'category_id' => $category->id, 'sku' => 'SKU-1', 'name' => 'One', 'price' => 1000, 'status' => ProductStatus::Active,
        ]);
    }

    private function asAdmin(): self
    {
        return $this->withToken($this->token('ADMIN'));
    }
}
