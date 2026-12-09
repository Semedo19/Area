package database

import (
	"strings"
	"testing"

	"area/server/internal/config"
	"area/server/internal/secret"
)

func TestConnConfigUsesEverySetting(t *testing.T) {
	db := config.Database{
		Host:     "db",
		Port:     6543,
		Name:     "area",
		User:     "area_migrator",
		Password: secret.New(`p@ss w'o\rd=`),
	}

	got, err := ConnConfig(db)
	if err != nil {
		t.Fatalf("ConnConfig: %v", err)
	}
	if got.Host != "db" || got.Port != 6543 || got.Database != "area" || got.User != "area_migrator" {
		t.Fatalf("got host=%q port=%d dbname=%q user=%q, want db 6543 area area_migrator",
			got.Host, got.Port, got.Database, got.User)
	}
	// The password is set as is, never escaped nor parsed.
	if got.Password != db.Password.Reveal() {
		t.Fatal("the password is not the configured one")
	}
}

func TestConnConfigQuotesEachValue(t *testing.T) {
	// Without quoting, the space would end the value and add a setting.
	db := config.Database{Host: "db", Port: 5432, Name: "area sslmode=disable", User: `o'brien\x`}

	got, err := ConnConfig(db)
	if err != nil {
		t.Fatalf("ConnConfig: %v", err)
	}
	if got.Database != db.Name || got.User != db.User {
		t.Fatalf("got dbname=%q user=%q, want %q and %q", got.Database, got.User, db.Name, db.User)
	}
}

func TestOpenFailsWhenTheDatabaseDoesNotAnswer(t *testing.T) {
	// Port 1 on the loopback: nothing listens there, the connection is refused.
	db := config.Database{
		Host:     "127.0.0.1",
		Port:     1,
		Name:     "area",
		User:     "area_api",
		Password: secret.New("never-printed"),
	}

	pool, err := Open(t.Context(), db)
	if err == nil {
		pool.Close()
		t.Fatal("Open succeeded without a database")
	}
	if strings.Contains(err.Error(), "never-printed") {
		t.Fatalf("the error prints the password: %v", err)
	}
}
