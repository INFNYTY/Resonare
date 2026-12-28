package sqlite

import (
	"context"
	"database/sql"
	"strings"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/internal/server/store/sqlstore"
	_ "modernc.org/sqlite"
)

func Open(ctx context.Context, dsn string) (store.Store, error) {
	fullDSN := dsn
	if !strings.Contains(fullDSN, "_pragma=") {
		sep := "?"
		if strings.Contains(fullDSN, "?") {
			sep = "&"
		}
		fullDSN = fullDSN + sep + store.DefaultSQLitePragmas
	}
	db, err := sql.Open("sqlite", fullDSN)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	adapter := sqlstore.New(db, sqlstore.SQLiteDialect)
	if err := adapter.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return adapter, nil
}
