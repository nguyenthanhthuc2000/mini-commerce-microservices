<?php

declare(strict_types=1);

return [
    // Signs tokens. No other service may have this file.
    'private_key_path' => env('JWT_PRIVATE_KEY_PATH'),
    'public_key_path' => env('JWT_PUBLIC_KEY_PATH'),
    'issuer' => 'auth-service',
    'audience' => 'mini-commerce',
    'ttl_seconds' => 3600,
    'leeway_seconds' => 30,
];
