<?php

declare(strict_types=1);

namespace Tests\Feature;

use App\Enums\ProductStatus;
use App\Models\Category;
use App\Models\Product;
use App\Services\Catalog;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Illuminate\Support\Facades\DB;
use Illuminate\Testing\TestResponse;
use Illuminate\Validation\ValidationException;
use PHPUnit\Framework\Attributes\DataProvider;
use Tests\TestCase;

final class ProductTest extends TestCase
{
    use RefreshDatabase;

    public function test_list_shows_only_active_products_with_the_documented_meta(): void
    {
        $first = $this->product('One');
        $this->product('Hidden', ProductStatus::Inactive);
        $last = $this->product('Two');

        $this->getJson('/api/products?per_page=1')->assertOk()->assertExactJson([
            'data' => [[
                'id' => $last->id, 'category_id' => $this->category()->id, 'sku' => 'SKU-Two', 'name' => 'Two',
                'description' => null, 'price' => 1000, 'status' => 'ACTIVE',
            ]],
            'meta' => ['page' => 1, 'per_page' => 1, 'total' => 2],
        ]);
        $this->getJson('/api/products?per_page=1&page=2')->assertOk()->assertJsonPath('data.0.id', $first->id);
        $this->getJson('/api/products?page=9')->assertOk()->assertJsonPath('data', []);
    }

    public function test_search_and_category_filter(): void
    {
        $audio = Category::query()->create(['name' => 'Audio', 'slug' => 'audio']);
        $this->product('iPhone 16');
        $this->product('100% cotton case');
        $this->product('AirPods', category: $audio);

        $this->getJson('/api/products?search=iphone')->assertOk()->assertJsonPath('meta.total', 1);
        $this->getJson('/api/products?search=%25')->assertOk()->assertJsonPath('meta.total', 1); // a literal percent sign
        $this->getJson('/api/products?search=_')->assertOk()->assertJsonPath('meta.total', 0);
        $this->getJson("/api/products?category_id={$audio->id}")->assertOk()->assertJsonPath('data.0.name', 'AirPods')->assertJsonPath('meta.total', 1);
        $this->getJson('/api/products?search=&page=')->assertOk()->assertJsonPath('meta.total', 3);
        foreach (['per_page=101', 'per_page=0', 'page=x', 'category_id=x', 'search[]=a'] as $query) {
            $this->getJson("/api/products?{$query}")->assertBadRequest()->assertJsonPath('error.code', 'VALIDATION_ERROR');
        }
    }

    public function test_detail_hides_inactive_products(): void
    {
        $active = $this->product('One');
        $inactive = $this->product('Hidden', ProductStatus::Inactive);
        $this->getJson("/api/products/{$active->id}")->assertOk()->assertJsonPath('data.name', 'One');
        foreach ([$inactive->id, 999_999, 'abc'] as $id) {
            $this->getJson("/api/products/{$id}")->assertNotFound()->assertJsonPath('error.code', 'NOT_FOUND');
        }
    }

    public function test_admins_see_inactive_products_too(): void
    {
        $active = $this->product('One');
        $inactive = $this->product('Hidden', ProductStatus::Inactive);

        $this->asAdmin('GET', '/api/admin/products')->assertOk()->assertJsonPath('meta', ['page' => 1, 'per_page' => 20, 'total' => 2])
            ->assertJsonPath('data.0.id', $inactive->id)->assertJsonPath('data.0.status', 'INACTIVE')->assertJsonPath('data.1.id', $active->id);
        $this->asAdmin('GET', '/api/admin/products?status=ACTIVE')->assertOk()->assertJsonPath('meta.total', 1)->assertJsonPath('data.0.id', $active->id);
        $this->asAdmin('GET', '/api/admin/products?search=sku-hid')->assertOk()->assertJsonPath('meta.total', 1);
        $this->asAdmin('GET', '/api/admin/products?search=%25')->assertOk()->assertJsonPath('meta.total', 0);
        $this->asAdmin('GET', '/api/admin/products?status=OTHER')->assertBadRequest()->assertJsonPath('error.code', 'VALIDATION_ERROR');
        $this->asAdmin('GET', "/api/admin/products/{$inactive->id}")->assertOk()->assertJsonPath('data.name', 'Hidden');
        $this->asAdmin('GET', '/api/admin/products/999999')->assertNotFound();

        foreach (['/api/admin/products', "/api/admin/products/{$inactive->id}"] as $path) {
            $this->withToken($this->token('USER'))->getJson($path)->assertForbidden()->assertJsonPath('error.code', 'FORBIDDEN');
            $this->flushHeaders();
            $this->getJson($path)->assertUnauthorized();
        }
    }

    public function test_categories(): void
    {
        $id = $this->category()->id;
        $this->getJson('/api/categories')->assertOk()
            ->assertExactJson(['data' => [['id' => $id, 'name' => 'Phones', 'slug' => 'phones']]]);
    }

    public function test_writes_require_an_admin(): void
    {
        $id = $this->product('One')->id;
        foreach ([['POST', '/api/products'], ['PUT', "/api/products/{$id}"], ['DELETE', "/api/products/{$id}"]] as [$method, $path]) {
            $this->flushHeaders();
            $this->json($method, $path, $this->payload())->assertUnauthorized()->assertJsonPath('error.code', 'UNAUTHENTICATED');
            foreach ([['exp' => time() - 60], ['aud' => 'other'], ['iss' => 'other']] as $claims) {
                $this->withToken($this->token('ADMIN', $claims))->json($method, $path, $this->payload())->assertUnauthorized();
            }
            $this->withToken($this->token('USER'))->json($method, $path, $this->payload())->assertForbidden()->assertJsonPath('error.code', 'FORBIDDEN');
        }
        $this->assertDatabaseCount('products', 1);
        $this->assertDatabaseHas('products', ['id' => $id, 'status' => 'ACTIVE']);
    }

    public function test_create(): void
    {
        $this->asAdmin('POST', '/api/products', $this->payload())->assertCreated()
            ->assertJsonPath('data.price', 20_000_000)->assertJsonPath('data.status', 'ACTIVE')->assertJsonPath('data.sku', 'NEW-1');
        $this->asAdmin('POST', '/api/products', $this->payload())->assertBadRequest()->assertJsonStructure(['error' => ['details' => ['sku']]]);
        $this->assertDatabaseCount('products', 1);
    }

    /** @param array<string, mixed> $change */
    #[DataProvider('invalidProducts')]
    public function test_create_validation(array $change, string $field): void
    {
        $this->asAdmin('POST', '/api/products', $this->payload($change))
            ->assertBadRequest()->assertJsonPath('error.code', 'VALIDATION_ERROR')->assertJsonStructure(['error' => ['details' => [$field]]]);
        $this->assertDatabaseCount('products', 0);
    }

    /** @return iterable<string, array{array<string, mixed>, string}> */
    public static function invalidProducts(): iterable
    {
        yield 'negative price' => [['price' => -1], 'price'];
        yield 'decimal price' => [['price' => 1.5], 'price'];
        yield 'price as text' => [['price' => '100'], 'price'];
        yield 'huge price' => [['price' => 1_000_000_000_001], 'price'];
        yield 'unknown category' => [['category_id' => 999_999], 'category_id'];
        yield 'no name' => [['name' => ''], 'name'];
        yield 'long sku' => [['sku' => str_repeat('a', 51)], 'sku'];
    }

    public function test_two_simultaneous_creates_with_one_sku_fail_like_validation(): void
    {
        $this->product('One');
        $this->expectException(ValidationException::class);
        app(Catalog::class)->create($this->payload(['sku' => 'SKU-One']));
    }

    public function test_update_cannot_change_the_sku(): void
    {
        $id = $this->product('One')->id;
        $change = ['category_id' => $this->category()->id, 'name' => 'Renamed', 'price' => 5];
        $this->asAdmin('PUT', "/api/products/{$id}", $change)->assertOk()
            ->assertJsonPath('data.name', 'Renamed')->assertJsonPath('data.price', 5)->assertJsonPath('data.sku', 'SKU-One');
        $this->asAdmin('PUT', "/api/products/{$id}", [...$change, 'sku' => 'OTHER'])->assertBadRequest()->assertJsonStructure(['error' => ['details' => ['sku']]]);
        $this->asAdmin('PUT', '/api/products/999999', $change)->assertNotFound();
    }

    public function test_delete_deactivates_and_update_can_reactivate(): void
    {
        $id = $this->product('One')->id;
        $this->asAdmin('DELETE', "/api/products/{$id}")->assertOk()->assertJsonPath('data.status', 'INACTIVE');
        $this->asAdmin('DELETE', "/api/products/{$id}")->assertOk();
        $this->assertDatabaseHas('products', ['id' => $id, 'status' => 'INACTIVE']);
        $this->getJson("/api/products/{$id}")->assertNotFound();

        $this->asAdmin('PUT', "/api/products/{$id}", ['category_id' => $this->category()->id, 'name' => 'One', 'price' => 1, 'status' => 'ACTIVE'])->assertOk();
        $this->getJson("/api/products/{$id}")->assertOk();
    }

    public function test_internal_lookup_includes_inactive_omits_unknown_and_uses_one_query(): void
    {
        $active = $this->product('One');
        $inactive = $this->product('Old', ProductStatus::Inactive);
        DB::enableQueryLog();
        $this->getJson("/internal/products?ids={$active->id},{$inactive->id},999999")->assertOk()->assertExactJson(['data' => [
            ['id' => $active->id, 'name' => 'One', 'price' => 1000, 'status' => 'ACTIVE'],
            ['id' => $inactive->id, 'name' => 'Old', 'price' => 1000, 'status' => 'INACTIVE'],
        ]]);
        self::assertCount(1, DB::getQueryLog());
        foreach (['', 'ids=', 'ids=a', 'ids=1,', 'ids=0', 'ids='.implode(',', range(1, 51))] as $query) {
            $this->getJson("/internal/products?{$query}")->assertBadRequest();
        }
        $this->getJson('/internal/products?ids='.implode(',', range(1, 50)))->assertOk();
    }

    public function test_seeder_can_run_twice(): void
    {
        $this->seed();
        $count = DB::table('products')->count();
        $this->seed();
        self::assertSame($count, DB::table('products')->count());
        self::assertGreaterThan(5, $count);
    }

    private function category(): Category
    {
        return Category::query()->firstOrCreate(['slug' => 'phones'], ['name' => 'Phones']);
    }

    private function product(string $name, ProductStatus $status = ProductStatus::Active, ?Category $category = null): Product
    {
        return Product::query()->create([
            'category_id' => ($category ?? $this->category())->id, 'sku' => "SKU-{$name}", 'name' => $name, 'price' => 1000, 'status' => $status,
        ]);
    }

    /** @param array<string, mixed> $change
     * @return array<string, mixed> */
    private function payload(array $change = []): array
    {
        return ['category_id' => $this->category()->id, 'sku' => 'NEW-1', 'name' => 'iPhone 16', 'price' => 20_000_000, 'description' => 'Demo', ...$change];
    }

    /** @param array<string, mixed> $data
     * @return TestResponse<\Symfony\Component\HttpFoundation\Response> */
    private function asAdmin(string $method, string $path, array $data = []): TestResponse
    {
        return $this->withToken($this->token('ADMIN'))->json($method, $path, $data);
    }
}
