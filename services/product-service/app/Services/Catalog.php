<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\ProductStatus;
use App\Models\Product;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Database\Eloquent\Collection;
use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Pagination\LengthAwarePaginator;
use Illuminate\Validation\ValidationException;

final class Catalog
{
    public function __construct(private readonly ProductListCache $listCache) {}

    /** @return LengthAwarePaginator<int, Product> products on sale, newest first */
    public function search(?string $search, ?int $categoryId, int $page, int $perPage): LengthAwarePaginator
    {
        $query = Product::query()->where('status', ProductStatus::Active);
        if ($search !== null && $search !== '') {
            $query->where('name', 'like', self::containing($search));
        }
        if ($categoryId !== null) {
            $query->where('category_id', $categoryId);
        }

        return $query->latest('id')->paginate($perPage, ['*'], 'page', $page);
    }

    /** @return LengthAwarePaginator<int, Product> all products, newest first; the search also covers the sku */
    public function searchAll(?string $search, ?ProductStatus $status, int $page, int $perPage): LengthAwarePaginator
    {
        $query = Product::query();
        if ($search !== null && $search !== '') {
            $pattern = self::containing($search);
            $query->where(static function (Builder $either) use ($pattern): void {
                $either->where('name', 'like', $pattern)->orWhere('sku', 'like', $pattern);
            });
        }
        if ($status !== null) {
            $query->where('status', $status);
        }

        return $query->latest('id')->paginate($perPage, ['*'], 'page', $page);
    }

    public function find(int $id): Product
    {
        return Product::query()->findOrFail($id);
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

        $this->listCache->invalidate();

        return $product->refresh();
    }

    /** @param array<string, mixed> $attributes */
    public function update(int $id, array $attributes): Product
    {
        $product = $this->find($id);
        $product->update($attributes);
        $this->listCache->invalidate();

        return $product;
    }

    /** Products are never deleted: orders and stock refer to them. */
    public function deactivate(int $id): Product
    {
        return $this->update($id, ['status' => ProductStatus::Inactive]);
    }

    /** A LIKE pattern in which the user's % and _ are ordinary characters. */
    private static function containing(string $text): string
    {
        return '%'.addcslashes($text, '\\%_').'%';
    }
}
