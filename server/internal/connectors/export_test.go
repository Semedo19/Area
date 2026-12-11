package connectors

// AllowedCallers exposes the callers of each operation to the tests, which
// compare them with the contract.
func AllowedCallers() map[string][]Caller {
	return allowedCallers
}
