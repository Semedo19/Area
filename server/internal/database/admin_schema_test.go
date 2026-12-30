package database

import "testing"

// These tests check 00023 (ADR 0035): the administration area.

const insertAudit = `INSERT INTO admin_audit (actor_id, actor, action, target) VALUES ($1, $2, $3, $4)`

func TestAdminSchemaRejectsInvalidRows(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	const insertService = "INSERT INTO service_state (service, disabled_at, disabled_by) VALUES ($1, now(), $2)"
	if _, err := conn.Exec(ctx, insertService, "github", ownerID); err != nil {
		t.Fatalf("disable a service: %v", err)
	}

	expectViolations(t, ctx, conn, []violation{
		{"a service disabled twice", insertService, []any{"github", ownerID}, "service_state_pkey"},
		{"a service id outside the catalogue format", insertService, []any{"Git Hub", ownerID}, "service_state_service_check"},
		{"a service disabled by an unknown account", insertService, []any{"discord", missingID}, "service_state_disabled_by_fkey"},
		{"an active service that keeps who disabled it", "UPDATE service_state SET disabled_at = NULL, enabled_at = now() WHERE service = $1",
			[]any{"github"}, "service_state_disabled_by_active_check"},
		{"an unknown action", insertAudit, []any{ownerID, "owner@example.com", "user.delete", "a@example.com"}, "admin_audit_action_check"},
		{"an action without its actor", insertAudit, []any{ownerID, "", "user.disable", "a@example.com"}, "admin_audit_actor_check"},
		{"an action without its target", insertAudit, []any{ownerID, "owner@example.com", "user.disable", ""}, "admin_audit_target_check"},
	})
}

// An account is active, and not an administrator, until someone says so.
func TestAdminSchemaDefaults(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	var admin, disabled bool
	if err := conn.QueryRow(ctx, "SELECT is_admin, disabled_at IS NOT NULL FROM user_account WHERE id = $1", ownerID).Scan(&admin, &disabled); err != nil {
		t.Fatal(err)
	}

	if admin || disabled {
		t.Fatalf("new account: administrator %t, disabled %t, want false and false", admin, disabled)
	}
}

// Deleting an administrator (SEC-GDPR) keeps what they did, and the services
// they disabled stay disabled.
func TestAdminSchemaOutlivesTheAdministrator(t *testing.T) {
	ctx, _, conn := migratedSchema(t)
	if _, err := conn.Exec(ctx, insertAudit, ownerID, "owner@example.com", "service.disable", "github"); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, "INSERT INTO service_state (service, disabled_at, disabled_by) VALUES ('github', now(), $1)", ownerID); err != nil {
		t.Fatal(err)
	}

	if _, err := conn.Exec(ctx, "DELETE FROM user_account WHERE id = $1", ownerID); err != nil {
		t.Fatalf("delete the administrator: %v", err)
	}

	if !rowExists(ctx, conn, "SELECT true FROM admin_audit WHERE actor_id IS NULL AND actor = 'owner@example.com'") {
		t.Error("the audit entry is gone, or lost its actor")
	}
	if !rowExists(ctx, conn, "SELECT true FROM service_state WHERE service = 'github' AND disabled_at IS NOT NULL AND disabled_by IS NULL") {
		t.Error("the service is enabled again")
	}
}

func TestAdminSchemaGrants(t *testing.T) {
	ctx, _, conn := migratedSchema(t)

	// No UPDATE nor DELETE: nobody rewrites the audit.
	expectTableGrants(t, ctx, conn, "admin_audit", map[string][]string{"area_api": {"SELECT", "INSERT"}})
	expectTableGrants(t, ctx, conn, "service_state", map[string][]string{
		"area_api":       {"SELECT", "INSERT"},
		"area_scheduler": {"SELECT"},
		"area_worker":    {"SELECT"},
	})

	for _, tt := range []struct {
		role, column, privilege string
		want                    bool
	}{
		// Only `migrate admin` gives the role: neither a new account nor an
		// existing one becomes an administrator through the API.
		{"area_api", "is_admin", "SELECT", true},
		{"area_api", "is_admin", "INSERT", false},
		{"area_api", "is_admin", "UPDATE", false},
		{"area_api", "disabled_at", "UPDATE", true},
		{"area_api", "enabled_at", "UPDATE", true},
		{"area_api", "disabled_at", "INSERT", false},
		// What registration and the OIDC login still write.
		{"area_api", "email", "INSERT", true},
		{"area_api", "password_hash", "INSERT", true},
		{"area_api", "confirmed_at", "INSERT", true},
		// The scheduler skips the disabled accounts, and learns nothing else.
		{"area_scheduler", "id", "SELECT", true},
		{"area_scheduler", "disabled_at", "SELECT", true},
		{"area_scheduler", "enabled_at", "SELECT", true},
		{"area_scheduler", "is_admin", "SELECT", false},
		{"area_scheduler", "email", "SELECT", false},
		{"area_scheduler", "password_hash", "SELECT", false},
		{"area_worker", "disabled_at", "SELECT", false},
		{"area_connectors", "disabled_at", "SELECT", false},
	} {
		var got bool
		if err := conn.QueryRow(ctx, "SELECT has_column_privilege($1, 'user_account', $2, $3)", tt.role, tt.column, tt.privilege).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != tt.want {
			t.Errorf("%s %s (%s) on user_account: got %t, want %t", tt.role, tt.privilege, tt.column, got, tt.want)
		}
	}
}
