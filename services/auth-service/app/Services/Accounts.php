<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\Role;
use App\Enums\UserStatus;
use App\Exceptions\ApiException;
use App\Models\User;
use Illuminate\Database\UniqueConstraintViolationException;
use Illuminate\Support\Facades\Hash;

final class Accounts
{
    public function register(string $name, string $email, string $password): User
    {
        $user = new User(['name' => $name, 'email' => $email, 'password' => $password]);
        $user->role = Role::User;
        $user->status = UserStatus::Active;
        try {
            $user->save();
        } catch (UniqueConstraintViolationException) { // also covers two simultaneous requests
            throw ApiException::emailTaken();
        }

        return $user;
    }

    /** Every failure looks the same, so nobody can find out which emails are registered. */
    public function authenticate(string $email, string $password): User
    {
        $user = User::query()->where('email', $email)->first();
        if ($user === null) {
            Hash::make($password); // spend the same time as a real check
            throw ApiException::invalidCredentials();
        }
        if (! Hash::check($password, $user->password) || $user->status !== UserStatus::Active) {
            throw ApiException::invalidCredentials();
        }

        return $user;
    }

    /** The user behind a valid token, unless the account has been removed or deactivated since. */
    public function current(int $id): User
    {
        $user = User::query()->find($id);
        if ($user === null || $user->status !== UserStatus::Active) {
            throw ApiException::unauthenticated();
        }

        return $user;
    }
}
