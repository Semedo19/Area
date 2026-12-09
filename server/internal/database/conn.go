package database

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"area/server/internal/config"
)

// ConnConfig turns the database settings into a pgx configuration, for
// Migrate. The string given to pgx never holds the password: it is set
// afterwards, so that no parse error can print it (ADR 0017).
func ConnConfig(db config.Database) (*pgx.ConnConfig, error) {
	connConfig, err := pgx.ParseConfig(connString(db))
	if err != nil {
		return nil, fmt.Errorf("parse database settings: %w", err)
	}
	connConfig.Password = db.Password.Reveal()
	return connConfig, nil
}

// connString writes the settings in the key=value form of libpq, without
// the password. Each value is quoted, so that a space or an apostrophe in a
// name cannot add another setting.
func connString(db config.Database) string {
	return strings.Join([]string{
		"host=" + quote(db.Host),
		"port=" + strconv.Itoa(db.Port),
		"dbname=" + quote(db.Name),
		"user=" + quote(db.User),
	}, " ")
}

// quote puts value between apostrophes, escaping the apostrophes and the
// backslashes it holds, as libpq expects.
func quote(value string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value)
	return "'" + escaped + "'"
}
