<?php

declare(strict_types=1);

return [
    'public_key_path' => env('JWT_PUBLIC_KEY_PATH'),
    'issuer' => 'auth-service',
    'audience' => 'mini-commerce',
    'leeway_seconds' => 30,
];
