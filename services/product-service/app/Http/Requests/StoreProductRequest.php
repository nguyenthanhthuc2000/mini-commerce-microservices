<?php

declare(strict_types=1);

namespace App\Http\Requests;

use Illuminate\Foundation\Http\FormRequest;

final class StoreProductRequest extends FormRequest
{
    /** Order Service refuses anything above this, which keeps order totals exact in JavaScript. */
    public const MAX_PRICE = 1_000_000_000_000;

    /** @return array<string, list<string>> */
    public function rules(): array
    {
        return [
            'category_id' => ['required', 'integer:strict', 'exists:categories,id'],
            'sku' => ['required', 'string', 'max:50', 'unique:products,sku'],
            'name' => ['required', 'string', 'max:255'],
            'description' => ['nullable', 'string', 'max:10000'],
            'price' => ['required', 'integer:strict', 'min:0', 'max:'.self::MAX_PRICE],
        ];
    }
}
