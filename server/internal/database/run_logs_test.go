package database

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"area/server/internal/config"
	"area/server/internal/connectors"
	"area/server/internal/connectors/github"
	"area/server/internal/connectorsclient"
	"area/server/internal/logging"
	areanode "area/server/internal/node"
	"area/server/internal/outbound"
	"area/server/internal/scheduler"
	"area/server/internal/secret"
	"area/server/internal/subscriptions"
	"area/server/internal/worker"
)

// This test is the criterion of SEC-CRYPTO on the logs (#107): no token, in
// clear or encrypted, appears in the logs of a full AREA run. The connectors,
// the scheduler and the worker run as in production, at the debug level,
// against a fake GitHub that repeats in its errors the token it receives.

// Tokens of the internal API in this test (ADR 0022).
const (
	logsAPIToken       = "caller-api-000000000000000000000000000"
	logsSchedulerToken = "caller-scheduler-1111111111111111111111"
	logsWorkerToken    = "caller-worker-222222222222222222222222" //nolint:gosec // made up for this test
	logsClientSecret   = "client-secret-of-the-oauth-app"
)

// lockedBuffer collects the logs of services that run at the same time.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// leakyGitHub is a GitHub whose tokens can be renewed. It keeps every secret
// it gives or receives, and its refusals quote the Authorization header.
type leakyGitHub struct {
	mu             sync.Mutex
	secrets        []string
	issues         []map[string]any
	comments       int
	refuseComments bool
}

func (g *leakyGitHub) keep(value string) string {
	g.secrets = append(g.secrets, value)
	return value
}

func (g *leakyGitHub) openIssue(id int, title string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.issues = append([]map[string]any{{
		"id": id, "number": id, "title": title, "html_url": "https://github.example/a/b/issues/1",
		"created_at": time.Now().UTC().Format(time.RFC3339), "user": map[string]any{"login": "octocat"}, "labels": []any{},
	}}, g.issues...)
}

func (g *leakyGitHub) refuse() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refuseComments = true
}

func (g *leakyGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	reply := func(status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	switch {
	case r.URL.Path == "/token":
		_ = r.ParseForm()
		if verifier := r.PostForm.Get("code_verifier"); verifier != "" {
			g.keep(verifier)
		}
		n := len(g.secrets)
		// Shorter than the margin of the renewal: each call renews first.
		reply(http.StatusOK, map[string]any{
			"access_token":  g.keep(fmt.Sprintf("gho_access%034d", n)),
			"refresh_token": g.keep(fmt.Sprintf("ghr_refresh%033d", n)), "expires_in": 30,
		})
	case r.Method == http.MethodGet && r.URL.Path == "/repos/a/b/issues":
		reply(http.StatusOK, g.issues)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/comments") && !g.refuseComments:
		g.comments++
		reply(http.StatusCreated, map[string]any{"html_url": "https://github.example/a/b/issues/1#comment"})
	default:
		w.Header().Set("X-Refused", r.Header.Get("Authorization"))
		reply(http.StatusUnauthorized, map[string]any{"message": "Bad credentials: " + r.Header.Get("Authorization")})
	}
}

// writtenForms lists how a log could hold value: as is, as slog or %q
// escapes it, in hexadecimal (%x, and how PostgreSQL shows a bytea), in
// base64 (how slog writes a []byte), and as the list of its bytes (%v).
func writtenForms(value []byte) []string {
	var line bytes.Buffer
	slog.New(slog.NewJSONHandler(&line, nil)).Info(string(value))
	_, escaped, _ := strings.Cut(line.String(), `"msg":"`)
	return []string{
		string(value), strings.TrimSuffix(escaped, "\"}\n"), strings.Trim(fmt.Sprintf("%q", value), `"`),
		hex.EncodeToString(value), strings.ToUpper(hex.EncodeToString(value)),
		strings.TrimRight(base64.StdEncoding.EncodeToString(value), "="), base64.RawURLEncoding.EncodeToString(value),
		strings.Trim(fmt.Sprintf("%v", value), "[]"),
	}
}

// findSecret returns the form under which text holds one of secrets.
func findSecret(text string, secrets [][]byte) (string, bool) {
	for _, value := range secrets {
		for _, form := range writtenForms(value) {
			if strings.Contains(text, form) {
				return form, true
			}
		}
	}
	return "", false
}

// The search finds a token however it is logged: without this, an empty
// result would prove nothing.
func TestFindSecretSeesEveryFormOfAToken(t *testing.T) {
	sealed := []byte("\x01\x9f\"\xfe<sealed>\\\x00\xff")
	for name, value := range map[string]any{
		"in clear": string(sealed), "bytes": sealed, "%x": fmt.Sprintf("%x", sealed), "%X": fmt.Sprintf("%X", sealed),
		"%v": fmt.Sprintf("%v", sealed), "a token in an error": fmt.Errorf("refused: Bearer %s", gitHubToken),
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			slog.New(slog.NewJSONHandler(&out, nil)).Info("leak", slog.Any("value", value))
			if _, found := findSecret(out.String(), [][]byte{sealed, []byte(gitHubToken)}); !found {
				t.Errorf("the search misses %s", out.String())
			}
		})
	}
	if form, found := findSecret(`{"msg":"request served"}`, [][]byte{sealed, []byte(gitHubToken)}); found {
		t.Errorf("the search finds %q in a harmless line", form)
	}
}

// logsEnv is the server of the test: three services, one log.
type logsEnv struct {
	t        *testing.T
	ctx      context.Context
	migrator *pgx.Conn
	gitHub   *leakyGitHub
	logs     *lockedBuffer
	links    *subscriptions.Service
	schedule *scheduler.Scheduler
	// secrets are the values that no log may hold: with those of gitHub, the
	// sealed tokens read from the database and the states of the links.
	secrets [][]byte
}

func newLogsEnv(t *testing.T) *logsEnv {
	t.Helper()
	ctx, migratorConfig, migrator := migratedSchema(t)
	pool := func(env, role string) *pgxpool.Pool { return rolePool(t, ctx, migrator, migratorConfig, env, role) }
	e := &logsEnv{t: t, ctx: ctx, migrator: migrator, gitHub: &leakyGitHub{}, logs: &lockedBuffer{}}
	for _, value := range []string{logsAPIToken, logsSchedulerToken, logsWorkerToken, logsClientSecret} {
		e.secrets = append(e.secrets, []byte(value))
	}
	api := httptest.NewServer(e.gitHub)
	t.Cleanup(api.Close)
	logger := logging.New(e.logs, slog.LevelDebug)

	registry, err := areanode.NewRegistry(github.NewService(api.URL))
	if err != nil {
		t.Fatal(err)
	}
	providers := map[string]connectors.OAuth2Provider{"github": {
		AuthorizeURL: github.AuthorizeURL, TokenURL: api.URL + "/token", Scopes: []string{github.Scope}, PKCE: true,
		ClientID: "area", ClientSecret: secret.New(logsClientSecret),
	}}
	credentials := map[string]connectors.Credential{"github": func(client *http.Client, sub connectors.Subscription) (areanode.Call, error) {
		return areanode.Call{HTTP: github.UserClient(client, api.URL, sub.Access)}, nil
	}}
	callers := connectors.NewCallers(config.CallerTokens{
		API: secret.New(logsAPIToken), Scheduler: secret.New(logsSchedulerToken), Worker: secret.New(logsWorkerToken),
	})
	client := outbound.New(outbound.Timeouts{Connect: time.Second, Header: 2 * time.Second, Total: 3 * time.Second})
	store := connectors.NewPostgresStore(pool(envConnectorsURL, "area_connectors"), testCipher(t, 1))
	internal := httptest.NewServer(connectors.NewRouter(callers,
		connectors.NewServer(registry, providers, credentials, store, client, logger), logger))
	t.Cleanup(internal.Close)
	caller := func(token string) *connectorsclient.Client {
		c, err := connectorsclient.New(config.ConnectorsClient{URL: internal.URL + connectors.BaseURL, Token: secret.New(token)})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	e.links = subscriptions.NewService(subscriptions.NewPostgresStore(pool(envAPIURL, "area_api")), caller(logsAPIToken),
		"http://localhost:8080", "http://localhost:4200")
	// As cmd/scheduler and cmd/worker do.
	schedulerClient, workerClient := caller(logsSchedulerToken), caller(logsWorkerToken)
	e.schedule, err = scheduler.New(pool(envSchedulerURL, "area_scheduler"),
		func(ctx context.Context, w scheduler.Watch, since time.Time) (areanode.PollResult, error) {
			return schedulerClient.PollAction(ctx, connectorsclient.Poll{
				WatchID: w.ID, UserID: w.UserID, NodeType: w.Action, Params: w.Params, Since: since,
			})
		}, defaultSettings, logger)
	if err != nil {
		t.Fatal(err)
	}
	workerPool := pool(envWorkerURL, "area_worker")
	execute := worker.NewExecutor(workerPool, registry, func(ctx context.Context, call worker.ReactionCall) (areanode.Values, error) {
		return workerClient.ExecuteReaction(ctx, connectorsclient.Reaction{
			RunID: call.RunID, NodeID: call.NodeID, UserID: call.UserID, NodeType: call.NodeType, Params: call.Params,
		})
	}, logger)
	startWorker(t, ctx, workerPool, 1, execute, logger)
	return e
}

// linkGitHub runs the whole link of the test account (ADR 0016).
func (e *logsEnv) linkGitHub() {
	e.t.Helper()
	owner := uuid.MustParse(ownerID)
	consent, err := e.links.Authorize(e.ctx, owner, "github", subscriptions.ClientWeb)
	if err != nil {
		e.t.Fatalf("Authorize: %v", err)
	}
	state, code := mustQuery(e.t, consent).Get("state"), "authorization-code-canary"
	e.secrets = append(e.secrets, []byte(state), []byte(code))
	if _, err := e.links.Callback(e.ctx, "github", state, code, ""); err != nil {
		e.t.Fatalf("Callback: %v", err)
	}
	if got, err := e.links.Complete(e.ctx, owner, "github", state, code); err != nil || got != "active" {
		e.t.Fatalf("Complete() = %q, %v; want active", got, err)
	}
	e.keepSealedTokens()
}

// keepSealedTokens adds the tokens now stored, encrypted, to the secrets.
func (e *logsEnv) keepSealedTokens() {
	e.t.Helper()
	row := readSubscription(e.t, e.ctx, e.migrator, uuid.MustParse(ownerID), "github")
	if len(row.Access) == 0 || len(row.Refresh) == 0 {
		e.t.Fatal("no sealed token stored")
	}
	e.secrets = append(e.secrets, row.Access, row.Refresh)
}

// cycle runs one cycle of the scheduler, then waits for the runs in status
// to be n.
func (e *logsEnv) cycle(status string, n int) {
	e.t.Helper()
	if err := e.schedule.Cycle(e.ctx); err != nil {
		e.t.Fatalf("cycle: %v", err)
	}
	waitFor(e.t, 30*time.Second, fmt.Sprintf("%d runs %s", n, status), func() bool {
		return rowExists(e.ctx, e.migrator, "SELECT true WHERE (SELECT count(*) FROM run WHERE status = $1) = $2", status, n)
	})
	e.keepSealedTokens()
}

// A row that a constraint refuses is quoted in the log of PostgreSQL, tokens
// included, unless compose.yaml keeps its messages terse. A database started
// before that setting needs docker compose up -d db to take it.
func TestTheDatabaseDoesNotLogTheRowsItRefuses(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	var verbosity string
	if err := conn.QueryRow(ctx, "SHOW log_error_verbosity").Scan(&verbosity); err != nil {
		t.Fatal(err)
	}
	if verbosity != "terse" {
		t.Fatalf("log_error_verbosity is %s, want terse, as compose.yaml sets it: recreate the container of the database", verbosity)
	}
}

func TestNoTokenInTheLogsOfARun(t *testing.T) {
	e := newLogsEnv(t)
	e.linkGitHub()
	workflow, err := insertWorkflow(e.ctx, e.migrator, []node{trigger(), {"node_1", "reaction", "main", 1, "github.comment_issue"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`UPDATE workflow_node SET params = '{"repo": "a/b"}' WHERE workflow_id = $1 AND node_id = 'trigger'`,
		`UPDATE workflow_node SET params = '{"repo": "a/b", "number": "{{ trigger.number }}", "text": "Seen: {{ trigger.title }}"}'
			WHERE workflow_id = $1 AND node_id = 'node_1'`,
		"UPDATE workflow SET active = true, activated_at = now() - interval '1 hour' WHERE id = $1",
	} {
		if _, err := e.migrator.Exec(e.ctx, sql, workflow); err != nil {
			t.Fatal(err)
		}
	}

	// A run that succeeds, its token renewed on the way.
	e.gitHub.openIssue(1, "Crash")
	e.cycle("succeeded", 1)
	// A run whose token GitHub refuses, quoting it, even once renewed.
	e.gitHub.refuse()
	e.gitHub.openIssue(2, "Crash again")
	e.cycle("held", 1)
	// A poll that finds its stored token altered.
	e.linkGitHub()
	if _, err := e.migrator.Exec(e.ctx, "UPDATE subscription SET access_token = set_byte(access_token, 20, get_byte(access_token, 20) # 1)"); err != nil {
		t.Fatal(err)
	}
	e.keepSealedTokens()
	if err := e.schedule.Cycle(e.ctx); err != nil {
		t.Fatalf("cycle: %v", err)
	}

	e.gitHub.mu.Lock()
	secrets := e.secrets
	for _, value := range e.gitHub.secrets {
		secrets = append(secrets, []byte(value))
	}
	e.gitHub.mu.Unlock()
	logs := e.logs.String()
	// What the three services say on this path: without it, the search would
	// be made in the logs of nothing.
	for _, want := range []string{
		"POST /internal/subscriptions/{service}", "POST /internal/actions/poll", "POST /internal/reactions/execute",
		"access token renewed", "subscription paused: its token was rejected", "stored token altered",
		"worker started", "poll failed",
	} {
		if !strings.Contains(logs, want) {
			t.Errorf("the logs do not hold %q: the path was not covered", want)
		}
	}
	if form, found := findSecret(logs, secrets); found {
		t.Errorf("the logs hold a secret, as %q, in:\n%s", form, logs)
	}

	// What the run leaves in the database, which the users and the operators
	// read (SEC-CRYPTO.md, §4.2).
	var recorded string
	if err := e.migrator.QueryRow(e.ctx, `SELECT concat_ws(E'\n',
		(SELECT string_agg(r::text, E'\n') FROM run r), (SELECT string_agg(s::text, E'\n') FROM run_step s),
		(SELECT string_agg(j::text, E'\n') FROM river_job j))`).Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recorded, "token_rejected") || !strings.Contains(recorded, "Seen: ") && !strings.Contains(recorded, "#comment") {
		t.Errorf("runs recorded: %s\nwant the one that succeeded and the one refused", recorded)
	}
	if form, found := findSecret(recorded, secrets); found {
		t.Errorf("the runs hold a secret, as %q, in:\n%s", form, recorded)
	}
}
