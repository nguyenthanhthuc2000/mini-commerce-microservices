<?php

declare(strict_types=1);

namespace App\Models;

use App\Enums\Role;
use App\Enums\UserStatus;
use Illuminate\Database\Eloquent\Model;

/**
 * @property int $id
 * @property string $name
 * @property string $email
 * @property string $password
 * @property Role $role
 * @property UserStatus $status
 */
final class User extends Model
{
    /** role and status are left out on purpose: they are never set from a request. */
    protected $fillable = ['name', 'email', 'password'];

    protected $hidden = ['password'];

    /** @return array<string, string> */
    protected function casts(): array
    {
        return ['password' => 'hashed', 'role' => Role::class, 'status' => UserStatus::class];
    }
}
