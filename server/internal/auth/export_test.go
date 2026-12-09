package auth

import "time"

// SetClock replaces the clock of s, for the tests of package auth_test.
func (s *Service) SetClock(now func() time.Time) {
	s.now = now
}
