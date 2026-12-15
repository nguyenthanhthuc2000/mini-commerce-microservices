<?php

declare(strict_types=1);

namespace App\Http\Requests;

use Illuminate\Foundation\Http\FormRequest;

final class LookupProductsRequest extends FormRequest
{
    /** @return array<string, list<string>> */
    public function rules(): array
    {
        return ['ids' => ['required', 'string', 'regex:/\A[1-9][0-9]{0,17}(,[1-9][0-9]{0,17}){0,49}\z/']];
    }

    /** @return list<int> */
    public function ids(): array
    {
        return array_map(intval(...), explode(',', $this->string('ids')->value()));
    }
}
