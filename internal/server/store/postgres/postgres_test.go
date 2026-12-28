package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/INFNYTY/resonare/internal/server/store"
	"github.com/INFNYTY/resonare/internal/server/store/storetest"
)

func TestPostgresContract(t *testing.T) {
	dsn := os.Getenv("RESONARE_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("RESONARE_TEST_POSTGRES_DSN not set")
	}
	storetest.RunContract(t, func(t *testing.T) store.Store {
		t.Helper()
		s, err := Open(context.Background(), dsn)
		if err != nil {
			t.Fatalf("open postgres: %v", err)
		}
		return s
	})
}
