<?php

declare(strict_types=1);

namespace App\Logging;

use Monolog\Formatter\JsonFormatter;
use Monolog\LogRecord;

/** One flat JSON object per line, with the same field names as the Go services. */
final class JsonLineFormatter extends JsonFormatter
{
    public function format(LogRecord $record): string
    {
        $fields = [
            'time' => $record->datetime->format('Y-m-d\TH:i:s.uP'),
            'level' => $record->level->getName(),
            'msg' => $record->message,
            'service' => config('app.name'),
            ...$record->extra, // correlation_id comes from here
            ...$record->context,
        ];

        return $this->toJson($this->normalize($fields), true)."\n";
    }
}
