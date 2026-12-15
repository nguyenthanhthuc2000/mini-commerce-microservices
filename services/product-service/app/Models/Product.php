<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\ProductStatus;
use Illuminate\Database\Eloquent\Model;

/**
 * @property int $id
 * @property int $category_id
 * @property string $sku
 * @property string $name
 * @property string|null $description
 * @property int $price integer VND
 * @property ProductStatus $status
 */
final class Product extends Model
{
    protected $fillable = ['category_id', 'sku', 'name', 'description', 'price', 'status'];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return ['category_id' => 'integer', 'price' => 'integer', 'status' => ProductStatus::class];
    }
}
