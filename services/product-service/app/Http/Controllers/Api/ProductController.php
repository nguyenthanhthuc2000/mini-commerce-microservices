<?php

declare(strict_types=1);

namespace App\Http\Controllers\Api;

use App\Enums\ProductStatus;
use App\Http\Requests\ListAllProductsRequest;
use App\Http\Requests\ListProductsRequest;
use App\Http\Requests\StoreProductRequest;
use App\Http\Requests\UpdateProductRequest;
use App\Http\Resources\ProductResource;
use App\Models\Product;
use App\Services\Catalog;
use App\Services\ProductListCache;
use Illuminate\Http\JsonResponse;
use Illuminate\Pagination\LengthAwarePaginator;

final class ProductController
{
    private const DEFAULT_PER_PAGE = 20;

    public function __construct(
        private readonly Catalog $catalog,
        private readonly ProductListCache $listCache,
    ) {}

    public function index(ListProductsRequest $request): JsonResponse
    {
        $search = $request->filled('search') ? $request->string('search')->value() : null;
        $categoryId = $request->filled('category_id') ? $request->integer('category_id') : null;
        $page = $request->filled('page') ? $request->integer('page') : 1;
        $perPage = $request->filled('per_page') ? $request->integer('per_page') : self::DEFAULT_PER_PAGE;

        return new JsonResponse($this->listCache->remember(
            ['search' => $search, 'category_id' => $categoryId, 'page' => $page, 'per_page' => $perPage],
            fn (): array => $this->page($this->catalog->search($search, $categoryId, $page, $perPage)),
        ));
    }

    /** For admins: inactive products too. */
    public function indexAll(ListAllProductsRequest $request): JsonResponse
    {
        return new JsonResponse($this->page($this->catalog->searchAll(
            $request->filled('search') ? $request->string('search')->value() : null,
            $request->enum('status', ProductStatus::class),
            $request->filled('page') ? $request->integer('page') : 1,
            $request->filled('per_page') ? $request->integer('per_page') : self::DEFAULT_PER_PAGE,
        )));
    }

    /** For admins: an inactive product too. */
    public function showAny(int $id): ProductResource
    {
        return new ProductResource($this->catalog->find($id));
    }

    public function show(int $id): ProductResource
    {
        return new ProductResource($this->catalog->onSale($id));
    }

    public function store(StoreProductRequest $request): JsonResponse
    {
        /** @var array<string, mixed> $attributes */
        $attributes = $request->validated();

        return (new ProductResource($this->catalog->create($attributes)))->response()->setStatusCode(201);
    }

    public function update(UpdateProductRequest $request, int $id): ProductResource
    {
        /** @var array<string, mixed> $attributes */
        $attributes = $request->validated();

        return new ProductResource($this->catalog->update($id, $attributes));
    }

    public function destroy(int $id): ProductResource
    {
        return new ProductResource($this->catalog->deactivate($id));
    }

    /**
     * @param  LengthAwarePaginator<int, Product>  $page
     * @return array<string, mixed> plain values only, so that it can be cached
     */
    private function page(LengthAwarePaginator $page): array
    {
        return [
            'data' => ProductResource::collection($page->items())->resolve(),
            'meta' => ['page' => $page->currentPage(), 'per_page' => $page->perPage(), 'total' => $page->total()],
        ];
    }
}
