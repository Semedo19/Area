package workflows_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"area/server/internal/database"
	"area/server/internal/workflows"
	"area/server/migrations"
)

// These tests need a real PostgreSQL, with the URLs of internal/database:
// they are skipped when one is unset. The store runs as area_api, so that
// they also check its grants.
const (
	envMigratorURL = "TEST_DATABASE_URL"
	envAPIURL      = "TEST_API_DATABASE_URL"
)

func TestPostgresStoreKeepsTheTreeOfAWorkflow(t *testing.T) {
	ctx, store, _ := postgresStore(t)

	created, err := store.Create(ctx, alice, mvp(), 5)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := store.Get(ctx, alice, created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	if !reflect.DeepEqual(got.Definition, mvp()) {
		t.Fatalf("Get().Definition = %+v, want %+v", got.Definition, mvp())
	}
	if got.Version != 1 || got.Active || got.Paused || got.PausePolicy != workflows.PausePolicyProcess || got.NextNodeSeq != 5 {
		t.Fatalf("Get() = %+v, want version 1, inactive, not paused, process, next node 5", got)
	}
	if !got.CreatedAt.Equal(got.UpdatedAt) || !reflect.DeepEqual(got, created) {
		t.Fatalf("Get() = %+v, want the created workflow %+v, updated when created", got, created)
	}
}

// The criterion of #42: every request is limited to the workflows of the
// user of the session.
func TestPostgresStoreKeepsTheWorkflowsOfEachUser(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	first, _ := store.Create(ctx, alice, area("first"), 2)
	theirs, _ := store.Create(ctx, bob, area("theirs"), 2)
	second, _ := store.Create(ctx, alice, area("second"), 2)

	list, err := store.List(ctx, alice)
	if err != nil || len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("List() = %v, %v, want the two workflows of alice, the latest first", list, err)
	}
	if !reflect.DeepEqual(list[1].Definition, area("first")) {
		t.Fatalf("List()[1].Definition = %+v, want the nodes of that workflow", list[1].Definition)
	}

	id := theirs.ID
	calls := map[string]func() error{
		"Get":            func() error { _, err := store.Get(ctx, alice, id); return err },
		"Update":         func() error { _, err := store.Update(ctx, alice, id, 1, area("x"), 2); return err },
		"Delete":         func() error { return store.Delete(ctx, alice, id) },
		"Activate":       func() error { _, err := store.Activate(ctx, alice, id, 1); return err },
		"Deactivate":     func() error { _, err := store.Deactivate(ctx, alice, id); return err },
		"SetPausePolicy": func() error { _, err := store.SetPausePolicy(ctx, alice, id, workflows.PausePolicyIgnore); return err },
	}
	for name, call := range calls {
		if err := call(); !errors.Is(err, workflows.ErrNotFound) {
			t.Errorf("%s on the workflow of another user: got %v, want ErrNotFound", name, err)
		}
		if got, err := store.Get(ctx, bob, id); err != nil || !reflect.DeepEqual(got, theirs) {
			t.Fatalf("after %s by alice, the workflow of bob = %+v, %v, want it untouched", name, got, err)
		}
	}
}

func TestPostgresStoreReplacesTheDefinition(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	created, _ := store.Create(ctx, alice, mvp(), 5)

	if _, err := store.Update(ctx, alice, created.ID, 2, area("late"), 9); !errors.Is(err, workflows.ErrModified) {
		t.Fatalf("Update of a version not read: got %v, want ErrModified", err)
	}
	// The next node number never goes down.
	updated, err := store.Update(ctx, alice, created.ID, 1, area("renamed"), 2)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	if !reflect.DeepEqual(updated.Definition, area("renamed")) || updated.Version != 2 || updated.NextNodeSeq != 5 {
		t.Fatalf("Update() = %+v, want the new definition at version 2, next node still 5", updated)
	}
	if !updated.UpdatedAt.After(updated.CreatedAt) || !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("Update() dates = %v, %v, want a new updated_at only", updated.CreatedAt, updated.UpdatedAt)
	}
}

func TestPostgresStoreRefusesToChangeAWorkflowThatRuns(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	active, _ := store.Create(ctx, alice, area("active"), 2)
	if _, err := store.Activate(ctx, alice, active.ID, 1); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	running, _ := store.Create(ctx, alice, area("running"), 2)
	addRun(t, ctx, migrator, running.ID, "retrying")

	for _, tt := range []struct {
		id   uuid.UUID
		want error
	}{{active.ID, workflows.ErrActive}, {running.ID, workflows.ErrRunning}} {
		if _, err := store.Update(ctx, alice, tt.id, 1, area("x"), 2); !errors.Is(err, tt.want) {
			t.Errorf("Update: got %v, want %v", err, tt.want)
		}
		if err := store.Delete(ctx, alice, tt.id); !errors.Is(err, tt.want) {
			t.Errorf("Delete: got %v, want %v", err, tt.want)
		}
	}
}

// A run held until a reconnection does not block a change (ADR 0013), and
// the history goes with the workflow.
func TestPostgresStoreDeletesAWorkflowWithItsHistory(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	w, _ := store.Create(ctx, alice, area("held"), 2)
	addRun(t, ctx, migrator, w.ID, "held")
	addRun(t, ctx, migrator, w.ID, "succeeded")

	if _, err := store.Update(ctx, alice, w.ID, 1, area("held"), 2); err != nil {
		t.Fatalf("Update with a held run: %v", err)
	}
	if err := store.Delete(ctx, alice, w.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if _, err := store.Get(ctx, alice, w.ID); !errors.Is(err, workflows.ErrNotFound) {
		t.Fatalf("Get after Delete: got %v, want ErrNotFound", err)
	}
	var left int
	err := migrator.QueryRow(ctx, `SELECT (SELECT count(*) FROM workflow_node WHERE workflow_id = $1)
		+ (SELECT count(*) FROM run WHERE workflow_id = $1)`, w.ID).Scan(&left)
	if err != nil || left != 0 {
		t.Fatalf("%d nodes and runs left, %v, want none", left, err)
	}
}

func TestPostgresStoreActivatesAndDeactivates(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	w, _ := store.Create(ctx, alice, area("switch"), 2)

	if _, err := store.Activate(ctx, alice, w.ID, 2); !errors.Is(err, workflows.ErrModified) {
		t.Fatalf("Activate of a version not checked: got %v, want ErrModified", err)
	}
	active, err := store.Activate(ctx, alice, w.ID, 1)
	if err != nil || !active.Active || active.Version != 1 || !active.UpdatedAt.Equal(w.UpdatedAt) {
		t.Fatalf("Activate() = %+v, %v, want it active, its definition untouched", active, err)
	}
	// Already active: no effect, whatever the version.
	if again, err := store.Activate(ctx, alice, w.ID, 7); err != nil || !again.Active {
		t.Fatalf("Activate of an active workflow = %+v, %v, want it as it is", again, err)
	}
	inactive, err := store.Deactivate(ctx, alice, w.ID)
	if err != nil || inactive.Active {
		t.Fatalf("Deactivate() = %+v, %v, want it inactive", inactive, err)
	}

	// The threshold of the hooks stays until the next activation.
	var activatedAt *time.Time
	if err := migrator.QueryRow(ctx, `SELECT activated_at FROM workflow WHERE id = $1`, w.ID).Scan(&activatedAt); err != nil || activatedAt == nil {
		t.Fatalf("activated_at = %v, %v, want it kept", activatedAt, err)
	}
}

func TestPostgresStoreSetsThePausePolicy(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	w, _ := store.Create(ctx, alice, area("pause"), 2)

	got, err := store.SetPausePolicy(ctx, alice, w.ID, workflows.PausePolicyIgnore)

	if err != nil || got.PausePolicy != workflows.PausePolicyIgnore || got.Version != 1 || !got.UpdatedAt.Equal(w.UpdatedAt) {
		t.Fatalf("SetPausePolicy() = %+v, %v, want ignore, the definition untouched", got, err)
	}
}

// A workflow is paused while a Subscription that it uses is to reconnect
// (ADR 0008), and only then.
func TestPostgresStoreTellsAPausedWorkflow(t *testing.T) {
	ctx, store, migrator := postgresStore(t)
	w, _ := store.Create(ctx, alice, mvp(), 5)
	addSubscription(t, ctx, migrator, alice, "mail", "needs_reconnect") // not used by mvp
	addSubscription(t, ctx, migrator, bob, "chat", "needs_reconnect")   // of another user
	addSubscription(t, ctx, migrator, alice, "chat", "active")

	if got, _ := store.Get(ctx, alice, w.ID); got.Paused {
		t.Fatal("paused while its own subscriptions are active")
	}
	if _, err := migrator.Exec(ctx, `UPDATE subscription SET state = 'needs_reconnect' WHERE user_id = $1 AND service = 'chat'`, alice); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Get(ctx, alice, w.ID); !got.Paused {
		t.Fatal("not paused while its chat subscription is to reconnect")
	}
	if list, _ := store.List(ctx, alice); len(list) != 1 || !list[0].Paused {
		t.Fatalf("List() = %+v, want it paused there too", list)
	}

	linked, err := store.LinkedServices(ctx, alice)
	if err != nil || len(linked) != 2 {
		t.Fatalf("LinkedServices() = %v, %v, want chat and mail, whatever their state", linked, err)
	}
}

// Why the service refuses the NUL character before anything else
// (ErrNULText): PostgreSQL stores it neither in a text nor in a jsonb.
func TestPostgresStoreCannotKeepTheNULCharacter(t *testing.T) {
	ctx, store, _ := postgresStore(t)
	inParams := area("params")
	inParams.Reactions[0].Params = map[string]any{"text": "a\x00b"}

	for name, def := range map[string]workflows.Definition{"name": area("a\x00b"), "params": inParams} {
		if _, err := store.Create(ctx, alice, def, 2); err == nil {
			t.Errorf("Create with the NUL character in the %s: recorded, want an error of PostgreSQL", name)
		}
	}
}

// mvp is the shape of the MVP workflow (ADR 0007): a condition whose two
// branches hold reactions, after a reaction of the main chain.
func mvp() workflows.Definition {
	right := "bug"
	return workflows.Definition{
		Name:      "Bugs",
		Trigger:   workflows.Trigger{Type: "chat.mentioned", Params: map[string]any{"channel": "general"}},
		Reactions: []workflows.Reaction{{ID: "node_4", Type: "chat.react", Params: map[string]any{"emoji": "+1"}}},
		Condition: &workflows.Condition{
			ID: "node_1", Left: "{{ trigger.tags }}", Operator: "contains", Right: &right,
			Then: []workflows.Reaction{
				{ID: "node_2", Type: "chat.post", Params: map[string]any{"text": "{{ trigger.text }}", "count": float64(2)}},
				{ID: "node_3", Type: "notes.write", Params: map[string]any{"tags": []any{"a", "b"}}},
			},
			Else: []workflows.Reaction{},
		},
	}
}

// area is the smallest workflow: one Action, one REAction.
func area(name string) workflows.Definition {
	return workflows.Definition{
		Name:      name,
		Trigger:   workflows.Trigger{Type: "chat.mentioned", Params: map[string]any{}},
		Reactions: []workflows.Reaction{{ID: "node_1", Type: "chat.post", Params: map[string]any{"text": name}}},
	}
}

func addRun(t *testing.T, ctx context.Context, migrator *pgx.Conn, workflowID uuid.UUID, status string) {
	t.Helper()
	finished := status == "succeeded"
	_, err := migrator.Exec(ctx, `INSERT INTO run (workflow_id, status, trigger_type, occurred_at, finished_at)
		VALUES ($1, $2, 'chat.mentioned', now(), CASE WHEN $3 THEN now() END)`, workflowID, status, finished)
	if err != nil {
		t.Fatalf("add a %s run: %v", status, err)
	}
}

func addSubscription(t *testing.T, ctx context.Context, migrator *pgx.Conn, userID uuid.UUID, service, state string) {
	t.Helper()
	_, err := migrator.Exec(ctx, `INSERT INTO subscription (user_id, service, state) VALUES ($1, $2, $3)`, userID, service, state)
	if err != nil {
		t.Fatalf("add a subscription: %v", err)
	}
}

// postgresStore migrates a fresh schema, with the accounts of alice and bob,
// and returns a store connected as area_api, and the migrator connection.
func postgresStore(t *testing.T) (context.Context, *workflows.PostgresStore, *pgx.Conn) {
	t.Helper()
	migratorConfig := connConfigFromEnv(t, envMigratorURL)
	apiConfig := connConfigFromEnv(t, envAPIURL)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)

	schema := pgx.Identifier{fmt.Sprintf("test_workflows_%d", time.Now().UnixNano())}.Sanitize()
	migrator := connect(t, ctx, migratorConfig)
	for _, sql := range []string{"CREATE SCHEMA " + schema, "GRANT USAGE ON SCHEMA " + schema + " TO area_api"} {
		if _, err := migrator.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		if _, err := migrator.Exec(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("drop schema: %v", err)
		}
	})

	migratorConfig.RuntimeParams["search_path"] = schema
	if _, err := database.Migrate(ctx, migratorConfig, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := migrator.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{alice, bob} {
		if _, err := migrator.Exec(ctx, "INSERT INTO user_account (id, email) VALUES ($1, $2)", id, id.String()+"@example.com"); err != nil {
			t.Fatalf("create account: %v", err)
		}
	}
	apiConfig.RuntimeParams["search_path"] = schema
	return ctx, workflows.NewPostgresStore(connect(t, ctx, apiConfig)), migrator
}

func connConfigFromEnv(t *testing.T, key string) *pgx.ConnConfig {
	t.Helper()
	url := os.Getenv(key)
	if url == "" {
		t.Skipf("%s is unset: no database to test against", key)
	}
	connConfig, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", key, err)
	}
	return connConfig
}

func connect(t *testing.T, ctx context.Context, connConfig *pgx.ConnConfig) *pgx.Conn {
	t.Helper()
	conn, err := pgx.ConnectConfig(ctx, connConfig)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}
