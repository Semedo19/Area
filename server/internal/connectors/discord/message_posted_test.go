package discord_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"area/server/internal/node"
)

const (
	messagePosted = "discord.message_posted"
	listMessages  = "GET /api/v10/channels/" + channelID + "/messages"
	// epoch is the start of the Discord ids, in Unix milliseconds.
	epoch = 1420070400000
)

// since is the cursor of the polls, minus the margin of the scheduler.
var since = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

// idAt builds the n-th id of the millisecond of t, as Discord does.
func idAt(t time.Time, n int) string {
	return strconv.FormatInt((t.UnixMilli()-epoch)<<22+int64(n), 10)
}

// afterQuery is the query of a page of messages after the id after.
func afterQuery(after string) string {
	return url.Values{"after": {after}, "limit": {"100"}}.Encode()
}

// firstPage is the query of the first page read from since: after the id
// just before the first one of its millisecond.
func firstPage() string {
	return listMessages + "?" + afterQuery(strconv.FormatInt((since.UnixMilli()-epoch)<<22-1, 10))
}

// postedJSON is a message of a member, posted at t with the id id. extra
// adds or replaces fields, such as `"type": 7`.
func postedJSON(id string, t time.Time, content, extra string) string {
	if extra != "" {
		extra = ", " + extra
	}
	return fmt.Sprintf(`{"id": %q, "type": 0, "channel_id": %q, "content": %q, "timestamp": %q,
		"author": {"id": "1210000000000000001", "username": "alice"}%s}`,
		id, channelID, content, t.Format("2006-01-02T15:04:05.000000-07:00"), extra)
}

// page is a JSON list of messages, the newest first as Discord gives them.
func page(messages ...string) string {
	return "[" + strings.Join(messages, ",") + "]"
}

// fullPage is a page of 100 messages of members, posted from t on, one per
// millisecond, the newest first. It returns its newest id too.
func fullPage(t time.Time) (string, string) {
	messages := make([]string, 100)
	for i := range messages {
		at := t.Add(time.Duration(99-i) * time.Millisecond)
		messages[i] = postedJSON(idAt(at, 0), at, "hello", "")
	}
	return page(messages...), idAt(t.Add(99*time.Millisecond), 0)
}

func channelAnswers(list string) map[string]answer {
	answers := happyAnswers()
	answers[firstPage()] = answer{http.StatusOK, list}
	return answers
}

func poll(reg *node.Registry, client *http.Client, channel string) (node.PollResult, error) {
	return reg.Poll(context.Background(), messagePosted, map[string]any{"channel": channel}, since,
		node.Call{HTTP: client, Account: guildID})
}

func (f *fakeDiscord) listed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, r := range f.requests {
		if r.route == listMessages {
			out = append(out, r.query)
		}
	}
	return out
}

func TestMessagePostedFindsTheMessagesSinceTheCursor(t *testing.T) {
	first, second := since.Add(time.Second), since.Add(2*time.Second)
	list := page(
		postedJSON(idAt(second, 1), second, "the build is broken", ""),
		postedJSON(idAt(first, 0), first, "hello", ""),
	)
	fake, reg, client := startDiscord(t, channelAnswers(list))

	result, err := poll(reg, client, channelID)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(result.Occurrences) != 2 || len(result.Rejected) != 0 {
		t.Fatalf("result = %+v, want 2 occurrences", result)
	}
	got := result.Occurrences[0]
	if got.ID != idAt(second, 1) || !got.At.Equal(second) {
		t.Errorf("occurrence = %s at %s, want %s at %s", got.ID, got.At, idAt(second, 1), second)
	}
	want := node.Values{
		"content":     "the build is broken",
		"author":      "alice",
		"message_url": "https://discord.com/channels/" + guildID + "/" + channelID + "/" + idAt(second, 1),
	}
	for key, value := range want {
		if got.Outputs[key] != value {
			t.Errorf("outputs[%s] = %v, want %v", key, got.Outputs[key], value)
		}
	}
	// The channel is checked before it is read.
	if routes := fake.routes(); len(routes) != 2 || routes[0] != getChannel || routes[1] != listMessages {
		t.Errorf("calls = %v, want the channel, then the messages", routes)
	}
	if auth := fake.last().auth; auth != "Bot "+botCanary {
		t.Errorf("Authorization = %q, want the bot's token", auth)
	}
}

// A message read again by the next poll, within the margin of the
// scheduler, keeps its id: the scheduler records it once (ADR 0010).
func TestMessagePostedGivesTheSameIDTwice(t *testing.T) {
	at := since.Add(time.Second)
	_, reg, client := startDiscord(t, channelAnswers(page(postedJSON(idAt(at, 0), at, "hello", ""))))

	first, err := poll(reg, client, channelID)
	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	second, err := poll(reg, client, channelID)
	if err != nil {
		t.Fatalf("Poll again: %v", err)
	}

	if len(first.Occurrences) != 1 || len(second.Occurrences) != 1 || first.Occurrences[0].ID != second.Occurrences[0].ID {
		t.Errorf("polls = %+v then %+v, want the same message, with the same id", first, second)
	}
}

func TestMessagePostedLeavesOutBotsWebhooksAndDiscord(t *testing.T) {
	at := since.Add(time.Second)
	list := page(
		postedJSON(idAt(at, 5), at, "our bot", `"author": {"id": "1", "username": "area", "bot": true}`),
		postedJSON(idAt(at, 4), at, "a webhook", `"webhook_id": "1220000000000000001"`),
		postedJSON(idAt(at, 3), at, "", `"type": 7`), // a member joined
		postedJSON(idAt(at, 2), at, "", `"type": 6`), // a message was pinned
		postedJSON(idAt(at, 1), at, "a reply", `"type": 19`),
		postedJSON(idAt(at, 0), at, "a message", ""),
	)
	_, reg, client := startDiscord(t, channelAnswers(list))

	result, err := poll(reg, client, channelID)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	var contents []string
	for _, occ := range result.Occurrences {
		contents = append(contents, occ.Outputs["content"].(string))
	}
	if strings.Join(contents, ",") != "a reply,a message" {
		t.Errorf("found %q, want only the messages of members", contents)
	}
}

func TestMessagePostedReadsTheNextPage(t *testing.T) {
	full, newest := fullPage(since)
	last := since.Add(time.Second)
	answers := channelAnswers(full)
	answers[listMessages+"?"+afterQuery(newest)] = answer{http.StatusOK, page(postedJSON(idAt(last, 0), last, "last", ""))}
	fake, reg, client := startDiscord(t, answers)

	result, err := poll(reg, client, channelID)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(result.Occurrences) != 101 {
		t.Errorf("found %d messages, want 101", len(result.Occurrences))
	}
	if listed := fake.listed(); len(listed) != 2 || listed[1] != afterQuery(newest) {
		t.Errorf("pages read = %v, want the second one after %s", listed, newest)
	}
}

func TestMessagePostedReadsFivePagesAtMost(t *testing.T) {
	answers := happyAnswers()
	query := strings.TrimPrefix(firstPage(), listMessages+"?")
	for p := range 6 {
		full, newest := fullPage(since.Add(time.Duration(p) * time.Second))
		answers[listMessages+"?"+query] = answer{http.StatusOK, full}
		query = afterQuery(newest)
	}
	fake, reg, client := startDiscord(t, answers)

	result, err := poll(reg, client, channelID)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(fake.listed()) != 5 || len(result.Occurrences) != 500 {
		t.Errorf("read %d pages and found %d messages, want 5 and 500", len(fake.listed()), len(result.Occurrences))
	}
}

// A full page that holds nothing after the cursor would be asked for again,
// up to the bound: the poll stops there.
func TestMessagePostedStopsWhenAPageDoesNotMoveTheCursor(t *testing.T) {
	old, _ := fullPage(since.Add(-time.Hour))
	answers := happyAnswers()
	answers[listMessages] = answer{http.StatusOK, old}
	fake, reg, client := startDiscord(t, answers)

	result, err := poll(reg, client, channelID)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if listed := fake.listed(); len(listed) != 1 || len(result.Occurrences) != 0 {
		t.Errorf("read %d pages and found %d messages, want 1 and 0", len(listed), len(result.Occurrences))
	}
}

// Without a valid id, a message cannot be told from another: it is rejected,
// which the scheduler logs, and the other messages are kept.
func TestMessagePostedRejectsAnInvalidID(t *testing.T) {
	at := since.Add(time.Second)
	list := page(postedJSON("not-an-id", at, "broken", ""), postedJSON(idAt(at, 0), at, "hello", ""))
	_, reg, client := startDiscord(t, channelAnswers(list))

	result, err := poll(reg, client, channelID)

	if err != nil {
		t.Fatalf("Poll: %v", err)
	}
	if len(result.Rejected) != 1 || len(result.Occurrences) != 1 || result.Occurrences[0].ID != idAt(at, 0) {
		t.Errorf("result = %+v, want the message without a valid id rejected, and the other one", result)
	}
}

// Discord filters by id: the cursor becomes the id just before the first one
// of its millisecond. The documented example: the id 175928847299117063 was
// made at 1462015105796 ms.
func TestMessagePostedAsksForTheIdsOfTheCursor(t *testing.T) {
	fake, reg, client := startDiscord(t, happyAnswers())
	made := time.UnixMilli(1462015105796)

	_, _ = reg.Poll(context.Background(), messagePosted, map[string]any{"channel": channelID}, made,
		node.Call{HTTP: client, Account: guildID})

	if listed := fake.listed(); len(listed) != 1 || listed[0] != afterQuery("175928847298985983") {
		t.Errorf("pages read = %v, want one after 175928847298985983", listed)
	}
}

func TestMessagePostedChecksTheChannel(t *testing.T) {
	tests := []struct {
		name    string
		channel answer
		account string
		want    string
	}{
		{"channel of another server", answer{http.StatusOK, `{"id": "` + channelID + `", "guild_id": "` + otherGuild + `"}`}, guildID, node.CodeInvalidParams},
		{"direct message", answer{http.StatusOK, `{"id": "` + channelID + `", "type": 1}`}, guildID, node.CodeInvalidParams},
		{"unknown channel", answer{http.StatusNotFound, `{"code": 10003}`}, guildID, node.CodeInvalidParams},
		{"no linked server", happyAnswers()[getChannel], "", node.CodeForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := channelAnswers(page())
			answers[getChannel] = tt.channel
			fake, reg, client := startDiscord(t, answers)

			_, err := reg.Poll(context.Background(), messagePosted, map[string]any{"channel": channelID}, since,
				node.Call{HTTP: client, Account: tt.account})

			wantNodeError(t, err, tt.want, false)
			if listed := fake.listed(); len(listed) != 0 {
				t.Errorf("pages read = %v, want none", listed)
			}
		})
	}
}

func TestMessagePostedRefusedByDiscord(t *testing.T) {
	forbidden := answer{http.StatusForbidden, `{"message": "Missing Access", "code": 50001}`}
	tests := []struct {
		name  string
		guild answer
		want  string
	}{
		{"bot removed from the server", forbidden, node.CodeTokenRejected},
		{"voice channel without the right to connect", answer{http.StatusOK, `{"id": "` + guildID + `"}`}, node.CodeForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := happyAnswers()
			answers[listMessages] = forbidden
			answers[getGuild] = tt.guild
			_, reg, client := startDiscord(t, answers)

			_, err := poll(reg, client, channelID)

			wantNodeError(t, err, tt.want, false)
		})
	}
}

func TestMessagePostedFailures(t *testing.T) {
	tests := []struct {
		name      string
		answer    answer
		want      string
		retryable bool
	}{
		{"rate limited", answer{http.StatusTooManyRequests, `{"retry_after": 1.5}`}, node.CodeRateLimited, true},
		{"Discord down", answer{http.StatusServiceUnavailable, ""}, node.CodeServiceUnavailable, true},
		{"not a list", answer{http.StatusOK, `{"messages": []}`}, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := happyAnswers()
			answers[listMessages] = tt.answer
			_, reg, client := startDiscord(t, answers)

			_, err := poll(reg, client, channelID)

			wantNodeError(t, err, tt.want, tt.retryable)
		})
	}
}

func TestMessagePostedRefusesABadChannelID(t *testing.T) {
	fake, reg, client := startDiscord(t, happyAnswers())

	_, err := poll(reg, client, "general")

	wantNodeError(t, err, node.CodeInvalidParams, false)
	if routes := fake.routes(); len(routes) != 0 {
		t.Errorf("calls = %v, want none", routes)
	}
}
