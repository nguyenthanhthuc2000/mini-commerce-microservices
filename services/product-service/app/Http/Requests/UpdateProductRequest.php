<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Enums\ProductStatus;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;
use Illuminate\Validation\Rules\Enum;

final class UpdateProductRequest extends FormRequest
{
    /** @return array<string, list<string|Enum>> */
    public function rules(): array
    {
        return [
            'category_id' => ['required', 'integer:strict', 'exists:categories,id'],
            'sku' => ['prohibited'], // immutable after creation
            'name' => ['required', 'string', 'max:255'],
            'description' => ['nullable', 'string', 'max:10000'],
            'price' => ['required', 'integer:strict', 'min:0', 'max:'.StoreProductRequest::MAX_PRICE],
            'status' => ['sometimes', 'required', Rule::enum(ProductStatus::class)],
        ];
    }
}
