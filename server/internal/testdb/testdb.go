// Package testdb protegge i database dai test.
//
// Regola: i test che toccano PostgreSQL usano SOLO DB_TEST_URL, mai DB_URL.
// Se DB_TEST_URL manca il test viene saltato; se punta a un database il cui
// nome non contiene "test", o allo stesso database di DB_URL, il test fallisce
// subito, prima di aprire qualsiasi connessione.
package testdb

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"
)

// URL restituisce DB_TEST_URL dopo averla verificata e la imposta come DB_URL
// per la durata del test, così db.Open() si collega al DB di test.
func URL(t testing.TB) string {
	t.Helper()
	loadServerEnv()

	testURL := os.Getenv("DB_TEST_URL")
	if testURL == "" {
		t.Skip("DB_TEST_URL non impostata: test su database saltato (i test non usano mai DB_URL)")
	}
	if err := Check(testURL, os.Getenv("DB_URL")); err != nil {
		t.Fatalf("DB di test rifiutato: %v", err)
	}
	t.Setenv("DB_URL", testURL)
	return testURL
}

// Check verifica che testURL sia un database di test e non quello di produzione.
func Check(testURL, prodURL string) error {
	tc, err := pgconn.ParseConfig(testURL)
	if err != nil {
		return fmt.Errorf("DB_TEST_URL non valida: %w", err)
	}
	if !strings.Contains(strings.ToLower(tc.Database), "test") {
		return fmt.Errorf("il nome del database %q non contiene \"test\"", tc.Database)
	}
	if prodURL == "" {
		return nil
	}
	pc, err := pgconn.ParseConfig(prodURL)
	if err != nil {
		// DB_URL illeggibile: non possiamo confrontare, ma il nome è già "test".
		return nil
	}
	if strings.EqualFold(tc.Host, pc.Host) && tc.Port == pc.Port && tc.Database == pc.Database {
		return fmt.Errorf("DB_TEST_URL punta allo stesso database di DB_URL (%s)", tc.Database)
	}
	return nil
}

// loadServerEnv carica server/.env cercandolo risalendo dalla cartella del
// pacchetto in test fino al go.mod del server. Non sovrascrive variabili già
// impostate nell'ambiente.
func loadServerEnv() {
	dir, err := os.Getwd()
	if err != nil {
		return
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			_ = godotenv.Load(filepath.Join(dir, ".env"))
			return
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return
		}
		dir = parent
	}
}
