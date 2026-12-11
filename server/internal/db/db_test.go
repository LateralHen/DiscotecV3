package db_test

import (
	"context"
	"testing"

	"discotec/server/internal/db"
	"discotec/server/internal/testdb"
)

func TestConnection(t *testing.T) {
	testdb.URL(t)

	ctx := context.Background()

	if err := db.Open(ctx); err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		t.Fatalf("db.Ping: %v", err)
	}

	stats := db.GetStats()
	if stats.MaxConns == 0 {
		t.Error("MaxConns dovrebbe essere > 0")
	}
	t.Logf("Stats: total=%d idle=%d acquired=%d max=%d",
		stats.TotalConns, stats.IdleConns, stats.AcquiredConns, stats.MaxConns)
}
