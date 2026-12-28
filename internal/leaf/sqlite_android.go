//go:build android

package leaf

import (
	"strings"

	_ "github.com/mattn/go-sqlite3"
)

const sqliteDriverName = "sqlite3"

func formatSQLiteDSN(dsn string) string {
	if strings.Contains(dsn, "_foreign_keys=") {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + "_foreign_keys=1&_busy_timeout=5000&_journal_mode=WAL"
}