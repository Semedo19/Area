package ratelimit_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"area/server/internal/ratelimit"
)

// allowed counts how many of tries attempts of key are allowed.
func allowed(limiter *ratelimit.Limiter[string], key string, tries int) int {
	count := 0
	for range tries {
		if limiter.Allow(key) {
			count++
		}
	}
	return count
}

func TestAKeyIsRefusedPastItsLimit(t *testing.T) {
	limiter := ratelimit.New[string](3, time.Minute)

	if got := allowed(limiter, "a", 5); got != 3 {
		t.Fatalf("%d attempts allowed, want 3", got)
	}
	if !limiter.Allow("b") {
		t.Fatal("a key at its limit refuses another key")
	}
}

func TestAWindowEndsAfterItsFirstAttempt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := ratelimit.New[string](2, time.Minute)
		allowed(limiter, "a", 2)

		// Refused attempts do not make the window longer.
		time.Sleep(time.Minute - time.Second)
		if limiter.Allow("a") {
			t.Fatal("allowed before the end of the window")
		}
		time.Sleep(time.Second)
		if got := allowed(limiter, "a", 5); got != 2 {
			t.Fatalf("%d attempts allowed in the next window, want 2", got)
		}
	})
}

func TestARefundedAttemptDoesNotCount(t *testing.T) {
	limiter := ratelimit.New[string](1, time.Minute)

	for range 5 {
		if !limiter.Allow("a") {
			t.Fatal("refused although every attempt was refunded")
		}
		limiter.Refund("a")
	}
	// More refunds than attempts give no extra attempt.
	limiter.Refund("a")
	limiter.Refund("unknown")
	if got := allowed(limiter, "a", 5); got != 1 {
		t.Fatalf("%d attempts allowed, want 1", got)
	}
}

func TestConcurrentAttemptsShareTheLimit(t *testing.T) {
	limiter := ratelimit.New[string](10, time.Minute)
	var count atomic.Int32
	var attempts sync.WaitGroup
	for range 100 {
		attempts.Go(func() {
			if limiter.Allow("a") {
				count.Add(1)
			}
		})
	}
	attempts.Wait()

	if got := count.Load(); got != 10 {
		t.Fatalf("%d concurrent attempts allowed, want 10", got)
	}
}

func TestTheKeysAreBounded(t *testing.T) {
	limiter := ratelimit.New[int](1, time.Minute)
	for key := range ratelimit.MaxKeys + 10 {
		if !limiter.Allow(key) {
			t.Fatalf("new key %d refused: a full limiter must still serve", key)
		}
	}

	if got := limiter.Len(); got != ratelimit.MaxKeys {
		t.Fatalf("%d keys kept, want %d", got, ratelimit.MaxKeys)
	}
}

func TestTheEndedWindowsAreForgotten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		limiter := ratelimit.New[int](1, time.Minute)
		for key := range 100 {
			limiter.Allow(key)
		}

		time.Sleep(2 * time.Minute)
		limiter.Allow(-1)

		if got := limiter.Len(); got != 1 {
			t.Fatalf("%d keys kept, want only the last one", got)
		}
	})
}
