<?php

declare(strict_types=1);

use App\Http\Controllers\HealthController;
use App\Http\Controllers\InternalProductController;
use Illuminate\Support\Facades\Route;

// Not routed by the gateway: reachable inside the Docker network only
Route::get('health', [HealthController::class, 'health']);
Route::get('ready', [HealthController::class, 'ready']);
Route::get('internal/products', InternalProductController::class);
