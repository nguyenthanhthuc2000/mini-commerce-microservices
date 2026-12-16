<?php

declare(strict_types=1);

namespace Tests\Feature;

use Illuminate\Routing\Route;
use Illuminate\Support\Facades\Route as Router;
use Symfony\Component\Yaml\Yaml;
use Tests\TestCase;

/** openapi.yaml at the root of the service documents exactly the routes the service serves. */
final class OpenApiTest extends TestCase
{
    private const METHODS = ['get', 'put', 'post', 'delete', 'patch', 'options'];

    public function test_the_spec_matches_the_routes(): void
    {
        /** @var array{paths: array<string, array<string, mixed>>} $spec */
        $spec = Yaml::parseFile(base_path('openapi.yaml'));
        $documented = [];
        foreach ($spec['paths'] as $path => $item) {
            foreach (array_intersect(array_keys($item), self::METHODS) as $method) {
                $documented[] = mb_strtoupper($method).' '.$path;
            }
        }

        $served = [];
        foreach (Router::getRoutes()->getRoutes() as $route) {
            /** @var Route $route */
            if (str_starts_with($route->uri(), 'storage/')) {
                continue; // Laravel's local file serving, not part of the API
            }
            foreach (array_diff($route->methods(), ['HEAD']) as $method) {
                $served[] = $method.' /'.$route->uri();
            }
        }

        sort($documented);
        sort($served);
        self::assertSame($served, $documented, 'Update openapi.yaml and docs/api-contracts.md together with the routes');
    }
}
