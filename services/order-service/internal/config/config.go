// Package config reads and validates the environment at startup.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Config holds every setting of the service.
type Config struct {
	HTTPPort         int
	DatabaseDSN      string
	DatabaseMaxConns int32
	ProductURL       string
	JWTPublicKeyPath string
	RabbitMQURL      string
}

// Load reads the configuration, reporting every problem at once.
func Load() (Config, error) {
	var errs []error
	required := func(name string) string {
		value := os.Getenv(name)
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
		return value
	}
	number := func(name string, fallback, low, high int64) int64 {
		value := os.Getenv(name)
		if value == "" {
			return fallback
		}
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < low || n > high {
			errs = append(errs, fmt.Errorf("%s must be between %d and %d", name, low, high))
			return fallback
		}
		return n
	}

	cfg := Config{
		HTTPPort:         int(number("HTTP_PORT", 8000, 1, 65535)),
		DatabaseDSN:      required("ORDER_DB_DSN"),
		DatabaseMaxConns: int32(number("ORDER_DB_MAX_CONNS", 20, 1, 100)), //nolint:gosec // bounded to 100 above
		ProductURL:       required("PRODUCT_SERVICE_URL"),
		JWTPublicKeyPath: required("JWT_PUBLIC_KEY_PATH"),
		RabbitMQURL:      required("RABBITMQ_URL"),
	}
	if u, err := url.Parse(cfg.ProductURL); cfg.ProductURL != "" && (err != nil || u.Host == "") {
		errs = append(errs, errors.New("PRODUCT_SERVICE_URL must be an absolute URL"))
	}
	if _, err := amqp.ParseURI(cfg.RabbitMQURL); cfg.RabbitMQURL != "" && err != nil {
		errs = append(errs, errors.New("RABBITMQ_URL is not a valid AMQP URL")) // the original error may quote the password
	}
	return cfg, errors.Join(errs...)
}
