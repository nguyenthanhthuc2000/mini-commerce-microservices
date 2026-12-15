<?php

declare(strict_types=1);

namespace App\Http\Controllers\Api;

use App\Http\Requests\LoginRequest;
use App\Http\Requests\RegisterRequest;
use App\Http\Resources\UserResource;
use App\Services\Accounts;
use App\Services\TokenIssuer;
use Illuminate\Http\JsonResponse;
use Illuminate\Http\Request;

final class AuthController
{
    public function __construct(
        private readonly Accounts $accounts,
        private readonly TokenIssuer $tokens,
    ) {}

    public function register(RegisterRequest $request): JsonResponse
    {
        /** @var array{name: string, email: string, password: string} $data */
        $data = $request->validated();
        $user = $this->accounts->register($data['name'], $data['email'], $data['password']);

        return (new UserResource($user))->response()->setStatusCode(201);
    }

    public function login(LoginRequest $request): JsonResponse
    {
        /** @var array{email: string, password: string} $data */
        $data = $request->validated();
        $user = $this->accounts->authenticate($data['email'], $data['password']);

        return new JsonResponse(['data' => [
            'access_token' => $this->tokens->issue($user),
            'token_type' => 'Bearer',
            'expires_in' => $this->tokens->ttl(),
            'user' => new UserResource($user),
        ]]);
    }

    public function me(Request $request): UserResource
    {
        return new UserResource($this->accounts->current($request->attributes->getInt('user_id')));
    }
}
