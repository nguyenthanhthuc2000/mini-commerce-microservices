<?php

declare(strict_types=1);

namespace App\Http\Controllers\Api;

use App\Http\Resources\CategoryResource;
use App\Models\Category;
use Illuminate\Http\JsonResponse;

final class CategoryController
{
    public function index(): JsonResponse
    {
        return new JsonResponse(['data' => CategoryResource::collection(Category::query()->oldest('name')->get())]);
    }
}
