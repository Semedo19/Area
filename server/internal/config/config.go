// Package config reads the settings of a service from its environment.
//
// Every setting comes from an environment variable (no file, no flag). An
// unset or empty variable takes its default value, or stops the service at
// startup when it has none; an invalid one stops it too. Each error names
// the variable. Secret settings are stored as secret.Value, and their errors
// never repeat the value.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"area/server/internal/outbound"
	"area/server/internal/secret"
)

// Environment variables read by Load.
const (
	EnvPort       = "PORT"
	EnvLogLevel   = "LOG_LEVEL"
	EnvDBHost     = "DB_HOST"
	EnvDBPort     = "DB_PORT"
	EnvDBName     = "DB_NAME"
	EnvDBUser     = "DB_USER"
	EnvDBPassword = "DB_PASSWORD"
	EnvWebOrigin  = "WEB_ORIGIN"
)

const (
	defaultPort     = 8080
	defaultLogLevel = slog.LevelInfo
	defaultDBPort   = 5432
	minPort         = 1
	maxPort         = 65535
)

// Config holds the settings shared by the services.
type Config struct {
	// Port is the TCP port the HTTP server listens on, on every interface.
	Port int
	// LogLevel is the lowest level written to the logs.
	LogLevel slog.Level
	// Database is where the service connects, and with which role.
	Database Database
	// WebOrigin is the origin of the web client, such as
	// https://area.example.com: the only one allowed to log in on the web,
	// and to send the session cookie on a request that changes data
	// (ADR 0008). Empty, none is.
	WebOrigin string
	// Outbound bounds the calls to third-party services. Only the connectors
	// service makes such calls.
	Outbound outbound.Timeouts
}

// Database holds the connection settings of PostgreSQL (ADR 0017). Each
// service connects with its own role (ADR 0014).
type Database struct {
	Host     string
	Port     int
	Name     string
	User     string
	Password secret.Value
}

// LookupFunc reads an environment variable. os.LookupEnv is one; tests pass
// a map instead, so that they never depend on the real environment.
type LookupFunc func(key string) (value string, ok bool)

// Load reads the configuration through lookup. It reports every invalid
// variable at once, not only the first one.
func Load(lookup LookupFunc) (Config, error) {
	cfg, err := parseShared(lookup)
	if err != nil {
		return Config{}, invalid(err)
	}
	return cfg, nil
}

// parseShared reads the settings shared by the services, and joins the
// errors of every invalid variable.
func parseShared(lookup LookupFunc) (Config, error) {
	port, portErr := parsePort(lookup, EnvPort, defaultPort)
	level, levelErr := parseLogLevel(lookup)
	db, dbErr := parseDatabase(lookup)
	webOrigin, webOriginErr := parseWebOrigin(lookup)
	timeouts, outboundErr := parseOutbound(lookup)
	if err := errors.Join(portErr, levelErr, dbErr, webOriginErr, outboundErr); err != nil {
		return Config{}, err
	}
	return Config{Port: port, LogLevel: level, Database: db, WebOrigin: webOrigin, Outbound: timeouts}, nil
}

func invalid(err error) error {
	return fmt.Errorf("invalid configuration: %w", err)
}

// read returns the value of key, and false when it is unset or empty.
func read(lookup LookupFunc, key string) (string, bool) {
	value, ok := lookup(key)
	if !ok || value == "" {
		return "", false
	}
	return value, true
}

// LoadPort reads only PORT, for the healthcheck of the API (cmd/api), which
// calls the service in its own container and needs nothing else.
func LoadPort(lookup LookupFunc) (int, error) {
	return parsePort(lookup, EnvPort, defaultPort)
}

func parsePort(lookup LookupFunc, key string, fallback int) (int, error) {
	raw, ok := read(lookup, key)
	if !ok {
		return fallback, nil
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < minPort || port > maxPort {
		return 0, fmt.Errorf("%s must be an integer between %d and %d, got %q", key, minPort, maxPort, raw)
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

// parseDatabase reads the connection settings. Only DB_PORT has a default:
// a missing host, database, role or password would connect somewhere else
// than intended, so it stops the service instead. The error names the
// variable, never the password.
func parseDatabase(lookup LookupFunc) (Database, error) {
	port, portErr := parsePort(lookup, EnvDBPort, defaultDBPort)
	db := Database{Port: port}
	var missing []error
	for _, field := range []struct {
		key  string
		dest *string
	}{
		{EnvDBHost, &db.Host},
		{EnvDBName, &db.Name},
		{EnvDBUser, &db.User},
	} {
		value, ok := read(lookup, field.key)
		if !ok {
			missing = append(missing, fmt.Errorf("%s must be set", field.key))
		}
		*field.dest = value
	}
	password, ok := read(lookup, EnvDBPassword)
	if !ok {
		missing = append(missing, fmt.Errorf("%s must be set", EnvDBPassword))
	}
	db.Password = secret.New(password)
	return db, errors.Join(append(missing, portErr)...)
}
