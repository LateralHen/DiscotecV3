package audit_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"discotec/server/internal/audit"
)

func writeTestLog(t *testing.T, dir, filename string, entries []map[string]any) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, e := range entries {
		line, _ := json.Marshal(e)
		f.Write(append(line, '\n'))
	}
}

func TestClear_DeletesJSONLFiles(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)

	writeTestLog(t, dir, "audit-2026-01-01.log", []map[string]any{{"log_id": "abc"}})
	writeTestLog(t, dir, "audit-2026-01-02.log", []map[string]any{{"log_id": "def"}})

	if err := a.Clear(context.Background()); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("dopo Clear attesi 0 file, trovati %d", len(entries))
	}
}

func TestClear_EmptyDirIsOK(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)
	if err := a.Clear(context.Background()); err != nil {
		t.Fatalf("Clear su dir vuota: %v", err)
	}
}

func TestClear_IgnoresNonLogFiles(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)

	writeTestLog(t, dir, "audit-2026-01-01.log", []map[string]any{{"log_id": "abc"}})
	os.WriteFile(filepath.Join(dir, "last-backup.txt"), []byte("ts"), 0644)

	if err := a.Clear(context.Background()); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "last-backup.txt")); err != nil {
		t.Error("Clear ha cancellato last-backup.txt, non doveva")
	}
	if _, err := os.Stat(filepath.Join(dir, "audit-2026-01-01.log")); err == nil {
		t.Error("Clear non ha cancellato il file audit")
	}
}

func TestFlush_RequiresDB(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)

	writeTestLog(t, dir, "audit-2026-01-01.log", []map[string]any{{
		"log_id": "550e8400-e29b-41d4-a716-446655440000",
		"ts":     "2026-01-01T13:00:00Z",
		"postazione": "Cassa", "action": "UPDATE",
		"resource_type": "release", "resource_id": "1",
		"payload": map[string]any{},
	}})

	err := a.Flush(context.Background())
	if err == nil {
		t.Error("Flush senza pool DB dovrebbe restituire errore")
	}
}
