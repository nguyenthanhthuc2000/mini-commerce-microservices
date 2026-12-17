<?php

declare(strict_types=1);

namespace Database\Seeders;

use App\Enums\ProductStatus;
use App\Models\Category;
use App\Models\Product;
use App\Services\ProductListCache;
use Illuminate\Database\Seeder;

/** Demo catalog. Running it again keeps existing products, including changed prices. */
final class DatabaseSeeder extends Seeder
{
    private const CATALOG = [
        ['Phones', 'phones', [
            ['IPHONE-16-001', 'iPhone 16', 20_000_000],
            ['GALAXY-S25-001', 'Samsung Galaxy S25', 18_500_000],
            ['PIXEL-10-001', 'Google Pixel 10', 17_000_000],
        ]],
        ['Audio', 'audio', [
            ['AIRPODS-4-001', 'AirPods 4', 5_000_000],
            ['SONY-XM6-001', 'Sony WH-1000XM6', 9_500_000],
            ['JBL-FLIP-001', 'JBL Flip 7', 2_800_000],
        ]],
        ['Laptops', 'laptops', [
            ['MACBOOK-AIR-001', 'MacBook Air 13', 27_000_000],
            ['THINKPAD-X1-001', 'ThinkPad X1 Carbon', 42_000_000],
        ]],
        ['Accessories', 'accessories', [
            ['USB-C-CABLE-001', 'USB-C Cable 1m', 150_000],
            ['CHARGER-65W-001', '65W GaN Charger', 690_000],
            ['CASE-IP16-001', 'iPhone 16 Case', 350_000],
        ]],
    ];

    public function run(ProductListCache $listCache): void
    {
        foreach (self::CATALOG as [$name, $slug, $products]) {
            $category = Category::query()->firstOrCreate(['slug' => $slug], ['name' => $name]);
            foreach ($products as [$sku, $product, $price]) {
                Product::query()->firstOrCreate(['sku' => $sku], [
                    'category_id' => $category->id, 'name' => $product, 'description' => "Demo product: {$product}",
                    'price' => $price, 'status' => ProductStatus::Active,
                ]);
            }
        }
        $listCache->invalidate();
    }
}
