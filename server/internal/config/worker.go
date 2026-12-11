package config

import (
	"errors"
	"fmt"
	"strconv"
)

// EnvWorkerMaxRuns is read by LoadWorker only.
const EnvWorkerMaxRuns = "WORKER_MAX_RUNS"

// maxWorkerRuns is the largest number of workers River accepts for a queue.
const maxWorkerRuns = 10_000

// Worker holds the settings of the worker service: the shared ones, its
// capacity, and how it reaches the connectors, which execute the REActions.
type Worker struct {
	Config
	// MaxRuns is how many runs the worker executes at the same time
	// (ENG-ASYNC, ADR 0010).
	MaxRuns    int
	Connectors ConnectorsClient
}

// LoadWorker reads the configuration of the worker through lookup. Like
// Load, it reports every invalid variable at once.
func LoadWorker(lookup LookupFunc) (Worker, error) {
	cfg, sharedErr := parseShared(lookup)
	maxRuns, maxRunsErr := parseMaxRuns(lookup)
	client, clientErr := parseConnectorsClient(lookup)
	if err := errors.Join(sharedErr, maxRunsErr, clientErr); err != nil {
		return Worker{}, invalid(err)
	}
	return Worker{Config: cfg, MaxRuns: maxRuns, Connectors: client}, nil
}

// parseMaxRuns reads WORKER_MAX_RUNS, which has no default: the capacity of
// the worker is always a choice written in the configuration.
func parseMaxRuns(lookup LookupFunc) (int, error) {
	raw, ok := read(lookup, EnvWorkerMaxRuns)
	if !ok {
		return 0, fmt.Errorf("%s must be set", EnvWorkerMaxRuns)
	}
	maxRuns, err := strconv.Atoi(raw)
	if err != nil || maxRuns < 1 || maxRuns > maxWorkerRuns {
		return 0, fmt.Errorf("%s must be an integer between 1 and %d, got %q", EnvWorkerMaxRuns, maxWorkerRuns, raw)
	}
	return maxRuns, nil
}
