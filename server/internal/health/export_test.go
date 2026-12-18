package health

import "time"

// SetClock replaces the clock that dates the kept result.
func (c *Checker) SetClock(now func() time.Time) { c.now = now }
