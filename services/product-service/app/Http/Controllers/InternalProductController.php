<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Http\Requests\LookupProductsRequest;
use App\Models\Product;
use App\Services\Catalog;
use Illuminate\Http\JsonResponse;

/** Batch lookup for Order Service. Never cached: prices must be current. */
final class InternalProductController
{
    public function __invoke(LookupProductsRequest $request, Catalog $catalog): JsonResponse
    {
        return new JsonResponse(['data' => $catalog->lookup($request->ids())->map(static fn (Product $product): array => [
            'id' => $product->id,
            'name' => $product->name,
            'price' => $product->price,
            'status' => $product->status->value,
        ])->values()]);
    }
}
