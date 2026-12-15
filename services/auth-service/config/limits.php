<?php

declare(strict_types=1);

// Attempts per minute
return [
    'login_per_ip' => (int) env('LOGIN_LIMIT_PER_IP', 30),
    'login_per_email' => (int) env('LOGIN_LIMIT_PER_EMAIL', 5),
    'register_per_ip' => (int) env('REGISTER_LIMIT_PER_IP', 10),
    'register_per_email' => (int) env('REGISTER_LIMIT_PER_EMAIL', 5),
];
