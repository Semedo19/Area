package subscriptions

import "time"

// SetNow replaces the clock of s, so that a test can let a state expire.
func SetNow(s *Service, now func() time.Time) {
	s.now = now
}
