<?php

declare(strict_types=1);

return [
    // Holds the rate limiter counters. "file" is per container: use "redis" to run several replicas.
    'default' => env('CACHE_STORE', 'file'),
    'stores' => [
        'array' => ['driver' => 'array', 'serialize' => false],
        'file' => ['driver' => 'file', 'path' => storage_path('framework/cache/data')],
        'redis' => ['driver' => 'redis', 'connection' => 'cache'],
    ],
    'prefix' => 'auth-service-cache-',
];
