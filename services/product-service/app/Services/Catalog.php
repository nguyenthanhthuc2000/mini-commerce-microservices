<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\ProductStatus;
use App\Models\Product;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Pagination\LengthAwarePaginator;
use Illuminate\Validation\ValidationException;

final class Catalog
{
    /** @return LengthAwarePaginator<int, Product> products on sale, newest first */
    public function search(?string $search, ?int $categoryId, int $page, int $perPage): LengthAwarePaginator
    {
        $query = Product::query()->where('status', ProductStatus::Active);
        if ($search !== null && $search !== '') {
            // The user's % and _ are ordinary characters
            $query->where('name', 'like', '%'.addcslashes($search, '\\%_').'%');
        }
        if ($categoryId !== null) {
            $query->where('category_id', $categoryId);
        }

        return $query->latest('id')->paginate($perPage, ['*'], 'page', $page);
    }

    /** A product on sale; inactive products do not exist for the public. */
    public function onSale(int $id): Product
    {
        return Product::query()->where('status', ProductStatus::Active)->findOrFail($id);
    }

    /**
     * @param  list<int>  $ids
     * @return Collection<int, Product> including inactive products; unknown ids are absent
     */
    public function lookup(array $ids): Collection
    {
        return Product::query()->whereKey($ids)->get(['id', 'name', 'price', 'status']);
    }

    /** @param array<string, mixed> $attributes */
    public function create(array $attributes): Product
    {
        $product = (new Product)->fill($attributes);
        $product->status = ProductStatus::Active;
        try {
            $product->save();
        } catch (UniqueConstraintViolationException) { // two simultaneous requests passed validation
            throw ValidationException::withMessages(['sku' => ['The sku has already been taken.']]);
        }

        return $product->refresh();
    }

    /** @param array<string, mixed> $attributes */
    public function update(int $id, array $attributes): Product
    {
        $product = Product::query()->findOrFail($id);
        $product->update($attributes);

        return $product;
    }

    /** Products are never deleted: orders and stock refer to them. */
    public function deactivate(int $id): Product
    {
        return $this->update($id, ['status' => ProductStatus::Inactive]);
    }
}
