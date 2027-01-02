package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/internal/server/store/sqlstore"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func Open(ctx context.Context, dsn string) (store.Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	adapter := sqlstore.New(db, sqlstore.PostgresDialect)
	if err := adapter.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return adapter, nil
}
