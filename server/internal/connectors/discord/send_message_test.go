package discord_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"area/server/internal/connectors/discord"
	"area/server/internal/node"
	"area/server/internal/secret"
)

const (
	sendMessage = "discord.send_message"
	guildID     = "1180000000000000001" // the server of the user's Subscription
	otherGuild  = "1180000000000000002"
	channelID   = "1190000000000000001"
	messageID   = "1200000000000000001"
	botCanary   = "bot-token-canary"
)

// fakeDiscord answers each "METHOD /path?query", or else "METHOD /path",
// with a status and a body, and records the requests it received.
type fakeDiscord struct {
	mu       sync.Mutex
	answers  map[string]answer
	requests []request
}

type answer struct {
	status int
	body   string
}

type request struct {
	route, auth, agent, body, query string
}

func (f *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	route := r.Method + " " + r.URL.Path
	f.mu.Lock()
	f.requests = append(f.requests, request{route, r.Header.Get("Authorization"), r.Header.Get("User-Agent"), string(body), r.URL.RawQuery})
	a, ok := f.answers[route+"?"+r.URL.RawQuery]
	if !ok {
		a, ok = f.answers[route]
	}
	f.mu.Unlock()
	if !ok {
		a = answer{http.StatusNotFound, `{"message": "404: Not Found", "code": 0}`}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(a.status)
	_, _ = io.WriteString(w, a.body)
}

func (f *fakeDiscord) routes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []string{}
	for _, r := range f.requests {
		out = append(out, r.route)
	}
	return out
}

func (f *fakeDiscord) last() request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.requests[len(f.requests)-1]
}

const (
	getChannel = "GET /api/v10/channels/" + channelID
	postInIt   = "POST /api/v10/channels/" + channelID + "/messages"
	getGuild   = "GET /api/v10/guilds/" + guildID
)

// happyAnswers is a channel of the linked server, where the bot may write.
func happyAnswers() map[string]answer {
	return map[string]answer{
		getChannel: {http.StatusOK, `{"id": "` + channelID + `", "type": 0, "guild_id": "` + guildID + `"}`},
		postInIt:   {http.StatusOK, `{"id": "` + messageID + `", "channel_id": "` + channelID + `"}`},
		getGuild:   {http.StatusOK, `{"id": "` + guildID + `"}`},
	}
}

// startDiscord serves the fake API, and returns it with the registry and
// the bot client the connectors service would build.
func startDiscord(t *testing.T, answers map[string]answer) (*fakeDiscord, *node.Registry, *http.Client) {
	t.Helper()
	fake := &fakeDiscord{answers: answers}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	apiURL := server.URL + "/api/v10"
	reg, err := node.NewRegistry(discord.NewService(apiURL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	return fake, reg, discord.BotClient(server.Client(), apiURL, secret.New(botCanary))
}

func params(channel, text string) map[string]any {
	return map[string]any{"channel": channel, "text": text}
}

func send(reg *node.Registry, client *http.Client, p map[string]any) (node.Values, error) {
	return reg.Execute(context.Background(), sendMessage, p, node.Call{HTTP: client, Account: guildID})
}

// wantNodeError checks that err is a *node.Error with this code and retry
// flag, and that its message never quotes the bot's token.
func wantNodeError(t *testing.T, err error, code string, retryable bool) {
	t.Helper()
	var nodeErr *node.Error
	if !errors.As(err, &nodeErr) {
		t.Fatalf("error = %v (%T), want a *node.Error", err, err)
	}
	if nodeErr.Code != code || nodeErr.Retryable != retryable {
		t.Errorf("error = %+v, want code %q, retryable %v", nodeErr, code, retryable)
	}
	if strings.Contains(err.Error(), botCanary) {
		t.Errorf("error %q quotes the bot token", err)
	}
}

func TestSendMessagePostsInTheLinkedServer(t *testing.T) {
	fake, reg, client := startDiscord(t, happyAnswers())

	out, err := send(reg, client, params(channelID, "New bug: crash at start"))

	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := node.Values{"message_url": "https://discord.com/channels/" + guildID + "/" + channelID + "/" + messageID}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("outputs = %v, want %v", out, want)
	}
	if got := fake.routes(); !reflect.DeepEqual(got, []string{getChannel, postInIt}) {
		t.Errorf("calls = %v, want the channel check, then the message", got)
	}
	post := fake.last()
	if post.auth != "Bot "+botCanary || !strings.HasPrefix(post.agent, "DiscordBot (") {
		t.Errorf("headers: Authorization %q, User-Agent %q", post.auth, post.agent)
	}
	var body struct {
		Content         string `json:"content"`
		AllowedMentions struct {
			Parse []string `json:"parse"`
		} `json:"allowed_mentions"`
	}
	if err := json.Unmarshal([]byte(post.body), &body); err != nil {
		t.Fatalf("message body %q: %v", post.body, err)
	}
	if body.Content != "New bug: crash at start" {
		t.Errorf("content = %q", body.Content)
	}
	// No one is notified: an empty list, not null, which Discord reads as its
	// default.
	if body.AllowedMentions.Parse == nil || len(body.AllowedMentions.Parse) != 0 {
		t.Errorf("allowed_mentions.parse = %v, want []", body.AllowedMentions.Parse)
	}
}

// A user must never make the bot speak outside the server they linked
// (ADR 0019): nothing is posted.
func TestSendMessageRefusesAChannelOutsideTheLinkedServer(t *testing.T) {
	tests := map[string]string{
		"another server": `{"id": "` + channelID + `", "type": 0, "guild_id": "` + otherGuild + `"}`,
		"direct message": `{"id": "` + channelID + `", "type": 1}`,
	}
	for name, channelJSON := range tests {
		t.Run(name, func(t *testing.T) {
			answers := happyAnswers()
			answers[getChannel] = answer{http.StatusOK, channelJSON}
			fake, reg, client := startDiscord(t, answers)

			_, err := send(reg, client, params(channelID, "hello"))

			wantNodeError(t, err, node.CodeInvalidParams, false)
			if got := fake.routes(); !reflect.DeepEqual(got, []string{getChannel}) {
				t.Errorf("calls = %v, want the channel check only", got)
			}
		})
	}
}

func TestSendMessageWithoutALinkedServer(t *testing.T) {
	for name, account := range map[string]string{"none": "", "malformed": "../users/@me"} {
		t.Run(name, func(t *testing.T) {
			fake, reg, client := startDiscord(t, happyAnswers())

			_, err := reg.Execute(context.Background(), sendMessage, params(channelID, "hello"), node.Call{HTTP: client, Account: account})

			wantNodeError(t, err, node.CodeForbidden, false)
			if got := fake.routes(); len(got) != 0 {
				t.Errorf("calls = %v, want none", got)
			}
		})
	}
}

func TestSendMessageUnknownChannel(t *testing.T) {
	answers := happyAnswers()
	delete(answers, getChannel)
	fake, reg, client := startDiscord(t, answers)

	_, err := send(reg, client, params(channelID, "hello"))

	wantNodeError(t, err, node.CodeInvalidParams, false)
	if got := fake.routes(); !reflect.DeepEqual(got, []string{getChannel}) {
		t.Errorf("calls = %v, want the channel check only", got)
	}
}

// Discord answers 403 both to a bot removed from the server and to a bot
// without the permission on the channel: reading the server tells them
// apart (ADR 0019).
func TestSendMessageRefusedByDiscord(t *testing.T) {
	forbidden := answer{http.StatusForbidden, `{"message": "Missing Access", "code": 50001}`}
	tests := []struct {
		name     string
		refused  string // the call answered 403
		guild    answer
		wantCode string
	}{
		{"bot removed, seen on the channel", getChannel, forbidden, node.CodeTokenRejected},
		{"bot removed, server unknown", getChannel, answer{http.StatusNotFound, `{"code": 10004}`}, node.CodeTokenRejected},
		{"channel hidden from the bot", getChannel, answer{http.StatusOK, `{"id": "` + guildID + `"}`}, node.CodeForbidden},
		{"bot removed, seen at the post", postInIt, forbidden, node.CodeTokenRejected},
		{"no right to write", postInIt, answer{http.StatusOK, `{"id": "` + guildID + `"}`}, node.CodeForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := happyAnswers()
			answers[tt.refused] = forbidden
			answers[getGuild] = tt.guild
			fake, reg, client := startDiscord(t, answers)

			_, err := send(reg, client, params(channelID, "hello"))

			wantNodeError(t, err, tt.wantCode, false)
			if got := fake.routes(); got[len(got)-1] != getGuild {
				t.Errorf("calls = %v, want the server read last", got)
			}
		})
	}
}

// When the server cannot be read either, the failure of that read stands.
func TestSendMessageRefusedWhileDiscordIsDown(t *testing.T) {
	answers := happyAnswers()
	answers[postInIt] = answer{http.StatusForbidden, `{"code": 50013}`}
	answers[getGuild] = answer{http.StatusBadGateway, ""}
	_, reg, client := startDiscord(t, answers)

	_, err := send(reg, client, params(channelID, "hello"))

	wantNodeError(t, err, node.CodeServiceUnavailable, true)
}

func TestSendMessageFailures(t *testing.T) {
	tests := []struct {
		name      string
		route     string
		answer    answer
		wantCode  string
		retryable bool
	}{
		// The bot's token is the application's: linking Discord again would
		// not fix it, so the user's workflows are not paused.
		{"bot token refused", getChannel, answer{http.StatusUnauthorized, `{"code": 0}`}, node.CodeForbidden, false},
		{"rate limited", postInIt, answer{http.StatusTooManyRequests, `{"retry_after": 1.5}`}, node.CodeRateLimited, true},
		{"Discord down", getChannel, answer{http.StatusServiceUnavailable, ""}, node.CodeServiceUnavailable, true},
		{"message refused", postInIt, answer{http.StatusBadRequest, `{"code": 50035}`}, node.CodeBadRequest, false},
		{"channel not JSON", getChannel, answer{http.StatusOK, `<html>`}, node.CodeInvalidResponse, false},
		{"empty answer", postInIt, answer{http.StatusOK, ``}, node.CodeInvalidResponse, false},
		{"message without id", postInIt, answer{http.StatusOK, `{"channel_id": "` + channelID + `"}`}, node.CodeInvalidResponse, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := happyAnswers()
			answers[tt.route] = tt.answer
			_, reg, client := startDiscord(t, answers)

			_, err := send(reg, client, params(channelID, "hello"))

			wantNodeError(t, err, tt.wantCode, tt.retryable)
		})
	}
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// A text too long for Discord is cut, so that a long issue body does not
// stop the message.
func TestSendMessageCutsALongText(t *testing.T) {
	tests := []struct {
		name, text, want string
	}{
		{"at the limit", strings.Repeat("a", 2000), strings.Repeat("a", 2000)},
		{"past the limit", strings.Repeat("a", 2500), strings.Repeat("a", 1999) + "…"},
		// An emoji counts twice: the text stays within the limit however
		// Discord counts it.
		{"emoji", strings.Repeat("🐛", 1500), strings.Repeat("🐛", 999) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake, reg, client := startDiscord(t, happyAnswers())

			if _, err := send(reg, client, params(channelID, tt.text)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			var body struct {
				Content string `json:"content"`
			}
			if err := json.Unmarshal([]byte(fake.last().body), &body); err != nil {
				t.Fatal(err)
			}
			if body.Content != tt.want || utf16Len(body.Content) > 2000 {
				t.Errorf("content of %d units, want %d", utf16Len(body.Content), utf16Len(tt.want))
			}
		})
	}
}

func TestValidateParams(t *testing.T) {
	reg, err := node.NewRegistry(discord.NewService(discord.APIURL))
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	tests := []struct {
		name   string
		params map[string]any
		want   []string // paths of the problems
	}{
		{"valid", params(channelID, "hello"), nil},
		{"text with a key path", params(channelID, "{{ trigger.title }}"), nil},
		{"channel as a key path", params("{{ trigger.channel }}", "hello"), nil},
		{"channel too short", params("123", "hello"), []string{"params.channel"}},
		{"channel as a link", params("https://discord.com/channels/1/2", "hello"), []string{"params.channel"}},
		{"blank text", params(channelID, "  \n "), []string{"params.text"}},
		{"missing text", map[string]any{"channel": channelID}, []string{"params.text"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, p := range reg.ValidateParams(node.KindReaction, sendMessage, tt.params) {
				got = append(got, p.Path)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("problems at %v, want %v", got, tt.want)
			}
		})
	}
}

// At run time, a text emptied by missing key paths fails the node before any
// call: Discord refuses an empty message.
func TestSendMessageEmptyTextAtRunTime(t *testing.T) {
	fake, reg, client := startDiscord(t, happyAnswers())

	_, err := send(reg, client, params(channelID, ""))

	wantNodeError(t, err, node.CodeInvalidParams, false)
	if got := fake.routes(); len(got) != 0 {
		t.Errorf("calls = %v, want none", got)
	}
}

// The bot's token goes to the Discord API only, never to another host the
// same client would call.
func TestBotClientSendsTheTokenToDiscordOnly(t *testing.T) {
	var auth, agent string
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		auth, agent = r.Header.Get("Authorization"), r.Header.Get("User-Agent")
	}))
	defer other.Close()
	client := discord.BotClient(other.Client(), "https://discord.com/api/v10", secret.New(botCanary))

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, other.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	_ = resp.Body.Close()

	if auth != "" || strings.HasPrefix(agent, "DiscordBot") {
		t.Errorf("another host received Authorization %q, User-Agent %q", auth, agent)
	}
}

func TestBotClientLeavesTheGivenClientUnchanged(t *testing.T) {
	base := &http.Client{}
	bot := discord.BotClient(base, discord.APIURL, secret.New(botCanary))

	if base.Transport != nil {
		t.Error("BotClient changed the transport of the given client")
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v", bot, bot.Transport, bot.Transport), botCanary) {
		t.Error("the printed bot client shows the token")
	}
}
