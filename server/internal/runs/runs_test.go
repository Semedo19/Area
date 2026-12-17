package runs_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"area/server/internal/runs"
	"area/server/internal/runs/runstest"
)

var (
	alice = uuid.MustParse("00000000-0000-4000-8000-00000000000a")
	bob   = uuid.MustParse("00000000-0000-4000-8000-00000000000b")
)

// start is the date of the first run of these tests.
var start = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// summary returns a run of workflowID created i seconds after start.
func summary(workflowID uuid.UUID, i int, status string) runs.Summary {
	return runs.Summary{
		ID: uuid.New(), WorkflowID: workflowID, WorkflowName: "flow", Status: status,
		CreatedAt: start.Add(time.Duration(i) * time.Second),
	}
}

// ids returns the ids of a list of runs, in its order.
func ids(list []runs.Summary) []uuid.UUID {
	out := make([]uuid.UUID, len(list))
	for i, r := range list {
		out[i] = r.ID
	}
	return out
}

func TestCursorRoundTripsAPosition(t *testing.T) {
	want := runs.Position{CreatedAt: time.Date(2026, 12, 15, 9, 0, 0, 123456000, time.UTC), ID: uuid.New()}

	got, err := runs.ParseCursor(want.Cursor())

	if err != nil || !got.CreatedAt.Equal(want.CreatedAt) || got.ID != want.ID {
		t.Fatalf("ParseCursor(Cursor()) = %+v, %v, want %+v", got, err, want)
	}
}

func TestParseCursorRejectsWhatNoPageReturned(t *testing.T) {
	valid := runs.Position{CreatedAt: start, ID: uuid.New()}.Cursor()
	for name, cursor := range map[string]string{
		"not base64":   "not a cursor!",
		"too short":    valid[:len(valid)-2],
		"too long":     valid + "AA",
		"padded":       valid + "=",
		"empty":        "",
		"plain number": "50",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := runs.ParseCursor(cursor); !errors.Is(err, runs.ErrInvalidCursor) {
				t.Fatalf("ParseCursor(%q) = %v, want ErrInvalidCursor", cursor, err)
			}
		})
	}
}

func TestListWalksTheHistoryPageByPage(t *testing.T) {
	store := runstest.NewStore()
	flow := uuid.New()
	var want []uuid.UUID
	for i := range 5 {
		r := summary(flow, i, "succeeded")
		store.Add(alice, runs.Run{Summary: r})
		want = append([]uuid.UUID{r.ID}, want...) // the latest first
	}
	service := runs.NewService(store)

	var got []uuid.UUID
	cursor := ""
	for page := 1; ; page++ {
		p, err := service.List(t.Context(), alice, runs.Filter{}, cursor, 2)
		if err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		got = append(got, ids(p.Items)...)
		if p.NextCursor == "" {
			if page != 3 || len(p.Items) != 1 {
				t.Fatalf("last page is page %d with %d runs, want page 3 with 1 run", page, len(p.Items))
			}
			break
		}
		cursor = p.NextCursor
	}

	if !slices.Equal(got, want) {
		t.Fatalf("runs = %v, want %v, the latest first, each once", got, want)
	}
}

func TestListHasNoNextPageWhenTheLimitIsExactlyReached(t *testing.T) {
	store := runstest.NewStore()
	flow := uuid.New()
	for i := range 2 {
		store.Add(alice, runs.Run{Summary: summary(flow, i, "succeeded")})
	}

	page, err := runs.NewService(store).List(t.Context(), alice, runs.Filter{}, "", 2)

	if err != nil || len(page.Items) != 2 || page.NextCursor != "" {
		t.Fatalf("List() = %d runs, cursor %q, %v, want the 2 runs and no next page", len(page.Items), page.NextCursor, err)
	}
}

// The runs that come while a client reads the history are newer than its
// cursor: they neither shift its next page nor show twice.
func TestListIsStableWhenRunsComeBetweenPages(t *testing.T) {
	store := runstest.NewStore()
	flow := uuid.New()
	first := summary(flow, 0, "succeeded")
	second := summary(flow, 1, "succeeded")
	store.Add(alice, runs.Run{Summary: first})
	store.Add(alice, runs.Run{Summary: second})
	service := runs.NewService(store)

	page, err := service.List(t.Context(), alice, runs.Filter{}, "", 1)
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != second.ID {
		t.Fatalf("first page = %v, %v, want the latest run", ids(page.Items), err)
	}
	store.Add(alice, runs.Run{Summary: summary(flow, 2, "queued")})
	page, err = service.List(t.Context(), alice, runs.Filter{}, page.NextCursor, 1)

	if err != nil || len(page.Items) != 1 || page.Items[0].ID != first.ID {
		t.Fatalf("second page = %v, %v, want the oldest run %v", ids(page.Items), err, first.ID)
	}
}

func TestListReadsOnlyTheRunsOfTheUserThatPassTheFilter(t *testing.T) {
	store := runstest.NewStore()
	flow, other := uuid.New(), uuid.New()
	kept := summary(flow, 0, "failed")
	store.Add(alice, runs.Run{Summary: kept})
	store.Add(alice, runs.Run{Summary: summary(flow, 1, "succeeded")})
	store.Add(alice, runs.Run{Summary: summary(other, 2, "failed")})
	store.Add(bob, runs.Run{Summary: summary(flow, 3, "failed")})
	failed := "failed"

	page, err := runs.NewService(store).List(t.Context(), alice, runs.Filter{WorkflowID: &flow, Status: &failed}, "", 10)

	if err != nil || !slices.Equal(ids(page.Items), []uuid.UUID{kept.ID}) {
		t.Fatalf("List() = %v, %v, want only the failed run of alice's workflow", ids(page.Items), err)
	}
}

func TestListRejectsAnInvalidCursor(t *testing.T) {
	_, err := runs.NewService(runstest.NewStore()).List(t.Context(), alice, runs.Filter{}, "nope", 10)

	if !errors.Is(err, runs.ErrInvalidCursor) {
		t.Fatalf("List() = %v, want ErrInvalidCursor", err)
	}
}

func TestListRejectsALimitBelowOne(t *testing.T) {
	_, err := runs.NewService(runstest.NewStore()).List(t.Context(), alice, runs.Filter{}, "", 0)

	if err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("List(limit 0) = %v, want an error on the limit", err)
	}
}

func TestListPassesOnTheErrorsOfTheStore(t *testing.T) {
	store := runstest.NewStore()
	store.Err = errors.New("database down")

	if _, err := runs.NewService(store).List(t.Context(), alice, runs.Filter{}, "", 10); !errors.Is(err, store.Err) {
		t.Fatalf("List() = %v, want the error of the store", err)
	}
}
