// Package config reads the settings of a service from its environment.
//
// Every setting comes from an environment variable (no file, no flag). An
// unset or empty variable takes its default value; an invalid one stops the
// service at startup with an error that names the variable. Secret settings
// are stored as secret.Value, and their errors never repeat the value.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
)

// Environment variables read by Load.
const (
	EnvPort     = "PORT"
	EnvLogLevel = "LOG_LEVEL"
)

const (
	defaultPort     = 8080
	defaultLogLevel = slog.LevelInfo
	minPort         = 1
	maxPort         = 65535
)

// Config holds the settings shared by the services.
type Config struct {
	// Port is the TCP port the HTTP server listens on, on every interface.
	Port int
	// LogLevel is the lowest level written to the logs.
	LogLevel slog.Level
}

// LookupFunc reads an environment variable. os.LookupEnv is one; tests pass
// a map instead, so that they never depend on the real environment.
type LookupFunc func(key string) (value string, ok bool)

// Load reads the configuration through lookup. It reports every invalid
// variable at once, not only the first one.
func Load(lookup LookupFunc) (Config, error) {
	port, portErr := parsePort(lookup)
	level, levelErr := parseLogLevel(lookup)
	if err := errors.Join(portErr, levelErr); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return Config{Port: port, LogLevel: level}, nil
}

// read returns the value of key, and false when it is unset or empty.
func read(lookup LookupFunc, key string) (string, bool) {
	value, ok := lookup(key)
	if !ok || value == "" {
		return "", false
	}
	return value, true
}

func parsePort(lookup LookupFunc) (int, error) {
	raw, ok := read(lookup, EnvPort)
	if !ok {
		return defaultPort, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < minPort || port > maxPort {
		return 0, fmt.Errorf("%s must be an integer between %d and %d, got %q", EnvPort, minPort, maxPort, raw)
	}
	return port, nil
}

func parseLogLevel(lookup LookupFunc) (slog.Level, error) {
	raw, ok := read(lookup, EnvLogLevel)
	if !ok {
		return defaultLogLevel, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(raw)); err != nil {
		return 0, fmt.Errorf("%s must be one of debug, info, warn, error, got %q", EnvLogLevel, raw)
	}
	return level, nil
}
