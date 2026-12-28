package ratelimit

// MaxKeys is maxKeys, for the tests of package ratelimit_test.
const MaxKeys = maxKeys

// Len returns how many keys the limiter holds.
func (l *Limiter[K]) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.windows)
}
