package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/joho/godotenv"

	"discotec/server/internal/db"
)

func TestConnection(t *testing.T) {
	_ = godotenv.Load("../../.env", ".env")

	if os.Getenv("DB_URL") == "" {
		t.Fatal("DB_URL non impostata")
	}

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
