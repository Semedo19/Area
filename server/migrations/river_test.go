package migrations_test

import (
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"area/server/migrations"
)

// riverFile matches our copies of River's migrations: <goose number>_river_<River version>.sql.
var riverFile = regexp.MustCompile(`^\d{5}_river_(\d{3})\.sql$`)

// TestRiverMigrationsMatchRiver checks the negative consequence of ADR 0017:
// each migration of the River version in go.mod has its copy here, and each
// copy runs River's SQL unchanged. Comments, goose annotations and our grants
// are left out of the comparison.
func TestRiverMigrationsMatchRiver(t *testing.T) {
	migrator, err := rivermigrate.New(riverpgxv5.New(nil), nil)
	if err != nil {
		t.Fatalf("river migrator: %v", err)
	}

	ours := map[int]string{}
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	for _, entry := range entries {
		match := riverFile.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		version, _ := strconv.Atoi(match[1])
		ours[version] = entry.Name()
	}

	for _, migration := range migrator.AllVersions() {
		// Version 1 creates River's own version table, unused here (ADR 0017).
		if migration.Version == 1 {
			continue
		}
		name, found := ours[migration.Version]
		if !found {
			t.Errorf("River migration %d (%s) has no copy in server/migrations", migration.Version, migration.Name)
			continue
		}
		delete(ours, migration.Version)
		content, err := fs.ReadFile(migrations.FS, name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		want := statements(strings.ReplaceAll(migration.SQLUp, "/* TEMPLATE: schema */", ""))
		got := slices.DeleteFunc(statements(string(content)), func(line string) bool {
			return strings.HasPrefix(line, "GRANT ")
		})
		if !slices.Equal(got, want) {
			t.Errorf("%s differs from River migration %d:\n got: %q\nwant: %q", name, migration.Version, got, want)
		}
	}
	for version, name := range ours {
		t.Errorf("%s copies River migration %d, which River does not have", name, version)
	}
}

// statements returns the lines of sql that PostgreSQL runs: neither blank nor
// a whole-line comment, trailing spaces trimmed.
func statements(sql string) []string {
	var lines []string
	for line := range strings.Lines(sql) {
		line = strings.TrimRight(line, " \t\r\n")
		if trimmed := strings.TrimSpace(line); trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		lines = append(lines, line)
	}
	return lines
}
