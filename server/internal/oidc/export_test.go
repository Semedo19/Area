package oidc

import "time"

// SetNow replaces the clock of s, so that a test can let a login expire.
func SetNow(s *Service, now func() time.Time) {
	s.now = now
}
