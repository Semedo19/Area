package config

import (
	"errors"
	"fmt"
	"time"
)

// Environment variables read by LoadScheduler only.
const (
	EnvSchedulerInterval   = "SCHEDULER_INTERVAL"
	EnvSchedulerPollMargin = "SCHEDULER_POLL_MARGIN"
	EnvOccurrenceRetention = "OCCURRENCE_RETENTION"
	defaultPollMargin      = time.Minute
	defaultRetention       = 30 * 24 * time.Hour
	minSchedulerInterval   = time.Second
	maxSchedulerInterval   = 24 * time.Hour
	maxPollMargin          = time.Hour
	minOccurrenceRetention = time.Hour
	maxOccurrenceRetention = 365 * 24 * time.Hour
)

// Scheduler holds the settings of the scheduler service (ADR 0010).
type Scheduler struct {
	Config
	// Interval is the time between two polling cycles.
	Interval time.Duration
	// PollMargin is how far before its cursor each poll reads again, so that
	// a workflow activated around a poll, or an item published late, is not
	// missed.
	PollMargin time.Duration
	// Retention is how long an occurrence is kept. An older item is ignored,
	// so that a purged occurrence never comes back as new.
	Retention time.Duration
	// Connectors is how the scheduler reaches the connectors, which poll the
	// Actions (ADR 0022).
	Connectors ConnectorsClient
}

// LoadScheduler reads the configuration of the scheduler through lookup.
// SCHEDULER_INTERVAL has no default: the polling pace is always a choice
// written in the configuration. The margin and the retention default to the
// values of ADR 0010, one minute and 30 days. CONNECTORS_URL and
// CONNECTORS_TOKEN are required, as for the worker.
func LoadScheduler(lookup LookupFunc) (Scheduler, error) {
	cfg, sharedErr := parseShared(lookup)
	interval, intervalErr := parseDuration(lookup, EnvSchedulerInterval, nil, minSchedulerInterval, maxSchedulerInterval)
	margin, marginErr := parseDuration(lookup, EnvSchedulerPollMargin, ptr(defaultPollMargin), 0, maxPollMargin)
	retention, retentionErr := parseDuration(lookup, EnvOccurrenceRetention, ptr(defaultRetention), minOccurrenceRetention, maxOccurrenceRetention)
	client, clientErr := parseConnectorsClient(lookup)
	if err := errors.Join(sharedErr, intervalErr, marginErr, retentionErr, clientErr); err != nil {
		return Scheduler{}, invalid(err)
	}
	return Scheduler{
		Config: cfg, Interval: interval, PollMargin: margin, Retention: retention, Connectors: client,
	}, nil
}

// parseDuration reads a Go duration between minimum and maximum. Without
// fallback, the variable is required.
func parseDuration(lookup LookupFunc, key string, fallback *time.Duration, minimum, maximum time.Duration) (time.Duration, error) {
	raw, ok := read(lookup, key)
	if !ok {
		if fallback == nil {
			return 0, fmt.Errorf("%s must be set", key)
		}
		return *fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value < minimum || value > maximum {
		return 0, fmt.Errorf("%s must be a duration between %s and %s, such as 1m, got %q", key, minimum, maximum, raw)
	}
	return value, nil
}

func ptr[T any](v T) *T { return &v }
