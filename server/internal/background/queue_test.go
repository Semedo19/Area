package background_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"area/server/internal/background"
)

const patience = 5 * time.Second

func TestCloseWaitsForEveryTaskAdded(t *testing.T) {
	queue := background.NewQueue(1, 10, slog.New(slog.DiscardHandler))
	var done atomic.Int32
	for range 5 {
		queue.Add("count", func(context.Context) error {
			time.Sleep(time.Millisecond)
			done.Add(1)
			return nil
		})
	}

	queue.Close(patience)

	if got := done.Load(); got != 5 {
		t.Fatalf("%d tasks done, want 5", got)
	}
}

func TestCloseCancelsTheTasksThatLast(t *testing.T) {
	queue := background.NewQueue(1, 1, slog.New(slog.DiscardHandler))
	ended := make(chan error, 1)
	queue.Add("endless", func(ctx context.Context) error {
		<-ctx.Done()
		ended <- ctx.Err()
		return ctx.Err()
	})

	queue.Close(time.Millisecond)

	select {
	case err := <-ended:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("task ended with %v, want it canceled", err)
		}
	default:
		t.Fatal("Close returned before the task ended")
	}
}

func TestAddNeverBlocks(t *testing.T) {
	logs := &bytes.Buffer{}
	queue := background.NewQueue(1, 1, slog.New(slog.NewTextHandler(logs, nil)))
	started, release := make(chan struct{}), make(chan struct{})
	queue.Add("busy", func(context.Context) error {
		close(started)
		<-release
		return nil
	})
	<-started
	queue.Add("waiting", func(context.Context) error { return nil })

	queue.Add("too many", func(context.Context) error { t.Error("a dropped task ran"); return nil })

	close(release)
	queue.Close(patience)
	queue.Add("too late", func(context.Context) error { t.Error("a task ran after Close"); return nil })
	for _, name := range []string{"too many", "too late"} {
		if !strings.Contains(logs.String(), `task="`+name+`"`) {
			t.Errorf("logs = %q, want the dropped task %q", logs, name)
		}
	}
}

func TestTheErrorOfATaskIsLogged(t *testing.T) {
	logs := &bytes.Buffer{}
	queue := background.NewQueue(1, 1, slog.New(slog.NewTextHandler(logs, nil)))
	queue.Add("fragile", func(context.Context) error { return errors.New("no route") })

	queue.Close(patience)

	if text := logs.String(); !strings.Contains(text, "task=fragile") || !strings.Contains(text, "no route") {
		t.Fatalf("logs = %q, want the task and its error", text)
	}
}
