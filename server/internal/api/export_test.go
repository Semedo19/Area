package api

import "maps"

// PublicOperations returns a copy of publicOperations, for the tests of
// package api_test.
func PublicOperations() map[string]bool {
	return maps.Clone(publicOperations)
}
