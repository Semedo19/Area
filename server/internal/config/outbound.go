package config

import (
	"errors"
	"fmt"
	"time"

	"area/server/internal/outbound"
)

// Environment variables read by LoadOutbound, in Go duration format: "5s",
// "1500ms".
const (
	EnvOutboundConnectTimeout = "OUTBOUND_CONNECT_TIMEOUT"
	EnvOutboundHeaderTimeout  = "OUTBOUND_HEADER_TIMEOUT"
	EnvOutboundTimeout        = "OUTBOUND_TIMEOUT"
)

// Defaults of the outgoing calls. Total matches the write timeout of our own
// HTTP server (httpserver): the row lock of a token refresh (ADR 0008) is
// held for 15 s at most.
const (
	defaultOutboundConnect = 5 * time.Second
	defaultOutboundHeader  = 10 * time.Second
	defaultOutboundTotal   = 15 * time.Second
	// maxOutboundTimeout keeps a misconfigured value from holding a worker
	// and a row lock for minutes.
	maxOutboundTimeout = 2 * time.Minute
)

// LoadOutbound reads the timeouts of the calls to third-party services. Only
// the connectors service makes such calls, so only it loads them. Each value
// is between 1ms and 2 minutes, and none is above the total.
func LoadOutbound(lookup LookupFunc) (outbound.Timeouts, error) {
	connect, connectErr := parseTimeout(lookup, EnvOutboundConnectTimeout, defaultOutboundConnect)
	header, headerErr := parseTimeout(lookup, EnvOutboundHeaderTimeout, defaultOutboundHeader)
	total, totalErr := parseTimeout(lookup, EnvOutboundTimeout, defaultOutboundTotal)
	if err := errors.Join(connectErr, headerErr, totalErr); err != nil {
		return outbound.Timeouts{}, fmt.Errorf("invalid configuration: %w", err)
	}
	var orderErr error
	if connect > total {
		orderErr = fmt.Errorf("%s (%s) must not exceed %s (%s)", EnvOutboundConnectTimeout, connect, EnvOutboundTimeout, total)
	}
	if header > total {
		orderErr = errors.Join(orderErr,
			fmt.Errorf("%s (%s) must not exceed %s (%s)", EnvOutboundHeaderTimeout, header, EnvOutboundTimeout, total))
	}
	if orderErr != nil {
		return outbound.Timeouts{}, fmt.Errorf("invalid configuration: %w", orderErr)
	}
	return outbound.Timeouts{Connect: connect, Header: header, Total: total}, nil
}

func parseTimeout(lookup LookupFunc, key string, fallback time.Duration) (time.Duration, error) {
	raw, ok := read(lookup, key)
	if !ok {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value < time.Millisecond || value > maxOutboundTimeout {
		return 0, fmt.Errorf("%s must be a duration between 1ms and %s, such as 10s, got %q", key, maxOutboundTimeout, raw)
	}
	return value, nil
}
