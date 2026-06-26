// Package config provides 12-factor configuration helpers (read from the
// environment) plus the common sub-configs that services compose. It has no
// external dependencies and validates required values explicitly.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// String returns the env var or def when unset/empty.
func String(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// Require returns the env var or an error when unset/empty.
func Require(key string) (string, error) {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v, nil
	}
	return "", fmt.Errorf("missing required env var %s", key)
}

// Int returns the env var parsed as int, or def.
func Int(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// Float returns the env var parsed as float64, or def.
func Float(key string, def float64) float64 {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

// Bool returns the env var parsed as bool, or def.
func Bool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

// Duration returns the env var parsed as a Go duration, or def.
func Duration(key string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}

// Log is the logging configuration.
type Log struct {
	Level  string
	Format string
}

// LogFromEnv reads logging configuration (LOG_LEVEL, LOG_FORMAT).
func LogFromEnv() Log {
	return Log{
		Level:  String("LOG_LEVEL", "info"),
		Format: String("LOG_FORMAT", "json"),
	}
}

// HTTP is the HTTP server configuration.
type HTTP struct {
	Addr            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
}

// HTTPFromEnv reads HTTP server configuration with the given default address.
func HTTPFromEnv(defaultAddr string) HTTP {
	return HTTP{
		Addr:            String("HTTP_ADDR", defaultAddr),
		ReadTimeout:     Duration("HTTP_READ_TIMEOUT", 15*time.Second),
		WriteTimeout:    Duration("HTTP_WRITE_TIMEOUT", 30*time.Second),
		ShutdownTimeout: Duration("HTTP_SHUTDOWN_TIMEOUT", 20*time.Second),
	}
}

// Postgres is the database configuration.
type Postgres struct {
	DSN      string
	MaxConns int
}

// PostgresFromEnv reads database configuration (DATABASE_URL required).
func PostgresFromEnv() (Postgres, error) {
	dsn, err := Require("DATABASE_URL")
	if err != nil {
		return Postgres{}, err
	}
	return Postgres{DSN: dsn, MaxConns: Int("DATABASE_MAX_CONNS", 10)}, nil
}

// NATS is the messaging configuration.
type NATS struct {
	URL    string
	Stream string
}

// NATSFromEnv reads NATS configuration (NATS_URL, NATS_STREAM).
func NATSFromEnv() NATS {
	return NATS{
		URL:    String("NATS_URL", "nats://localhost:4222"),
		Stream: String("NATS_STREAM", "BIOSTREAM"),
	}
}

// S3 is the object storage configuration.
type S3 struct {
	Endpoint  string
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	UseSSL    bool
}

// S3FromEnv reads object storage configuration. Endpoint, bucket and
// credentials are required.
func S3FromEnv() (S3, error) {
	endpoint, err := Require("S3_ENDPOINT")
	if err != nil {
		return S3{}, err
	}
	bucket, err := Require("S3_BUCKET")
	if err != nil {
		return S3{}, err
	}
	access, err := Require("S3_ACCESS_KEY")
	if err != nil {
		return S3{}, err
	}
	secret, err := Require("S3_SECRET_KEY")
	if err != nil {
		return S3{}, err
	}
	return S3{
		Endpoint:  endpoint,
		Region:    String("S3_REGION", "us-east-1"),
		Bucket:    bucket,
		AccessKey: access,
		SecretKey: secret,
		UseSSL:    Bool("S3_USE_SSL", false),
	}, nil
}

// OTel is the tracing configuration.
type OTel struct {
	Endpoint    string
	Insecure    bool
	SampleRatio float64
}

// Enabled reports whether trace export is configured.
func (o OTel) Enabled() bool { return o.Endpoint != "" }

// OTelFromEnv reads OpenTelemetry configuration. Tracing is disabled when
// OTEL_EXPORTER_OTLP_ENDPOINT is empty.
func OTelFromEnv() OTel {
	ep := String("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	ep = strings.TrimPrefix(ep, "http://")
	ep = strings.TrimPrefix(ep, "https://")
	return OTel{
		Endpoint:    ep,
		Insecure:    Bool("OTEL_EXPORTER_OTLP_INSECURE", true),
		SampleRatio: Float("OTEL_TRACES_SAMPLER_RATIO", 1.0),
	}
}
