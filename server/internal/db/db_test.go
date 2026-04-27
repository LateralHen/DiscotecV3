package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/joho/godotenv"

	"discotec/server/internal/db"
)

// TestConnection verifica l'intero ciclo Open → Ping → Stats → Close
// contro il container PostgreSQL reale (richiede il container attivo).
func TestConnection(t *testing.T) {
	_ = godotenv.Load("../../.env", ".env")

	if os.Getenv("DB_URL") == "" {
		t.Fatal("DB_URL non impostata — assicurati che .env esista nella root del progetto")
	}

	ctx := context.Background()

	// 1. Open
	t.Log("→ Apertura pool...")
	if err := db.Open(ctx); err != nil {
		t.Fatalf("db.Open fallito: %v", err)
	}
	defer db.Close()
	t.Log("✓ Pool aperto")

	// 2. Ping
	t.Log("→ Ping al DB...")
	if err := db.Ping(ctx); err != nil {
		t.Fatalf("db.Ping fallito: %v", err)
	}
	t.Log("✓ Ping OK")

	// 3. Stats
	stats := db.GetStats()
	t.Logf("✓ Stats: totale=%d idle=%d acquired=%d max=%d",
		stats.TotalConns, stats.IdleConns, stats.AcquiredConns, stats.MaxConns)

	if stats.MaxConns == 0 {
		t.Error("MaxConns dovrebbe essere > 0")
	}
}
