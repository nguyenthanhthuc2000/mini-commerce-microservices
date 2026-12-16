<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Support\Email;
use Closure;
use Illuminate\Foundation\Http\FormRequest;

final class RegisterRequest extends FormRequest
{
    /** bcrypt ignores everything after this many bytes */
    private const MAX_PASSWORD_BYTES = 72;

    /** @return array<string, list<string|Closure>> */
    public function rules(): array
    {
        return [
            'name' => ['required', 'string', 'max:150'],
            'email' => ['required', 'string', 'email:rfc', 'max:255'],
            'password' => ['required', 'string', 'min:8', static function (string $attribute, mixed $value, Closure $fail): void {
                if (is_string($value) && mb_strlen($value, '8bit') > self::MAX_PASSWORD_BYTES) {
                    $fail('The password must not be longer than '.self::MAX_PASSWORD_BYTES.' bytes.');
                }
            }],
        ];
    }

    protected function prepareForValidation(): void
    {
        $this->merge(['email' => Email::normalize($this->input('email'))]);
    }
}
