//go:build !android

package leaf

import (
	"strings"

	_ "modernc.org/sqlite"
)

const sqliteDriverName = "sqlite"

func formatSQLiteDSN(dsn string) string {
	if strings.Contains(dsn, "_pragma=") {
		return dsn
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	return dsn + sep + DefaultSQLitePragmas
}