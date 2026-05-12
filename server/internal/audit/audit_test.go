package audit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"discotec/server/internal/audit"
)

func TestLog_WritesJSONLEntry(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)

	ctx := audit.WithPostazione(context.Background(), "Cassa")
	a.Log(ctx, audit.Entry{
		Action:       audit.UPDATE,
		ResourceType: "release",
		ResourceID:   "123",
		Payload:      map[string]any{"title": "Test"},
	})

	date := time.Now().UTC().Format("2006-01-02")
	data, err := os.ReadFile(filepath.Join(dir, "audit-"+date+".log"))
	if err != nil {
		t.Fatalf("file audit non trovato: %v", err)
	}

	var entry struct {
		LogID        string          `json:"log_id"`
		TS           string          `json:"ts"`
		Postazione   string          `json:"postazione"`
		Action       string          `json:"action"`
		ResourceType string          `json:"resource_type"`
		ResourceID   string          `json:"resource_id"`
		Payload      json.RawMessage `json:"payload"`
	}
	line := strings.TrimRight(string(data), "\n")
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		t.Fatalf("JSONL non valido: %v\ncontenuto: %s", err, data)
	}

	if entry.LogID == "" {
		t.Error("log_id vuoto")
	}
	if entry.Postazione != "Cassa" {
		t.Errorf("postazione = %q, want Cassa", entry.Postazione)
	}
	if entry.Action != "UPDATE" {
		t.Errorf("action = %q, want UPDATE", entry.Action)
	}
	if entry.ResourceType != "release" {
		t.Errorf("resource_type = %q, want release", entry.ResourceType)
	}
	if entry.ResourceID != "123" {
		t.Errorf("resource_id = %q, want 123", entry.ResourceID)
	}
	if _, err := time.Parse(time.RFC3339, entry.TS); err != nil {
		t.Errorf("ts non è RFC3339: %q", entry.TS)
	}
}

func TestLog_DefaultPostazioneWhenMissing(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)

	a.Log(context.Background(), audit.Entry{
		Action:       audit.DELETE,
		ResourceType: "artist",
		ResourceID:   "456",
		Payload:      struct{}{},
	})

	date := time.Now().UTC().Format("2006-01-02")
	data, _ := os.ReadFile(filepath.Join(dir, "audit-"+date+".log"))

	var entry struct {
		Postazione string `json:"postazione"`
	}
	json.Unmarshal(data, &entry)
	if entry.Postazione != "sconosciuto" {
		t.Errorf("postazione = %q, want sconosciuto", entry.Postazione)
	}
}

func TestLog_MultipleEntriesOnePerLine(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)
	ctx := audit.WithPostazione(context.Background(), "Magazzino")

	for i := range 3 {
		a.Log(ctx, audit.Entry{
			Action:       audit.UPDATE,
			ResourceType: "inventory",
			ResourceID:   "1",
			Payload:      map[string]any{"qty": i},
		})
	}

	date := time.Now().UTC().Format("2006-01-02")
	data, _ := os.ReadFile(filepath.Join(dir, "audit-"+date+".log"))
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 3 {
		t.Errorf("attese 3 righe, trovate %d", len(lines))
	}
	for i, l := range lines {
		var e map[string]any
		if err := json.Unmarshal([]byte(l), &e); err != nil {
			t.Errorf("riga %d non è JSON valido: %v", i, err)
		}
	}
}

func TestLog_FileNameRotatesByDate(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)

	a.Log(context.Background(), audit.Entry{
		Action: audit.UPDATE, ResourceType: "label", ResourceID: "1", Payload: nil,
	})

	date := time.Now().UTC().Format("2006-01-02")
	if _, err := os.Stat(filepath.Join(dir, "audit-"+date+".log")); err != nil {
		t.Errorf("file audit-<oggi>.log non esiste: %v", err)
	}
}

func TestPostazioneMiddleware_InjectsHeader(t *testing.T) {
	var captured string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = audit.PostazioneFromCtx(r.Context())
	})
	handler := audit.PostazioneMiddleware(next)

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Postazione", "Cassa")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if captured != "Cassa" {
		t.Errorf("postazione = %q, want Cassa", captured)
	}
}

func TestPostazioneMiddleware_DefaultWhenMissing(t *testing.T) {
	var captured string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = audit.PostazioneFromCtx(r.Context())
	})
	handler := audit.PostazioneMiddleware(next)

	req := httptest.NewRequest("GET", "/", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if captured != "sconosciuto" {
		t.Errorf("postazione = %q, want sconosciuto", captured)
	}
}
