<?php

declare(strict_types=1);

namespace App\Http\Controllers\Api;

use App\Http\Requests\ListProductsRequest;
use App\Http\Requests\StoreProductRequest;
use App\Http\Requests\UpdateProductRequest;
use App\Http\Resources\ProductResource;
use App\Services\Catalog;
use Illuminate\Http\JsonResponse;

final class ProductController
{
    private const DEFAULT_PER_PAGE = 20;

    public function __construct(private readonly Catalog $catalog) {}

    public function index(ListProductsRequest $request): JsonResponse
    {
        $page = $this->catalog->search(
            $request->filled('search') ? $request->string('search')->value() : null,
            $request->filled('category_id') ? $request->integer('category_id') : null,
            $request->filled('page') ? $request->integer('page') : 1,
            $request->filled('per_page') ? $request->integer('per_page') : self::DEFAULT_PER_PAGE,
        );

        return new JsonResponse([
            'data' => ProductResource::collection($page->items()),
            'meta' => ['page' => $page->currentPage(), 'per_page' => $page->perPage(), 'total' => $page->total()],
        ]);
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
}
