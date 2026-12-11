package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
	"discotec/server/internal/testdb"
)

// fakeAuditor captures Log calls for assertions.
type fakeAuditor struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (f *fakeAuditor) Log(_ context.Context, e audit.Entry) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, e)
}

func (f *fakeAuditor) Flush(_ context.Context) error { return nil }
func (f *fakeAuditor) Clear(_ context.Context) error { return nil }

func (f *fakeAuditor) last() (audit.Entry, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.entries) == 0 {
		return audit.Entry{}, false
	}
	return f.entries[len(f.entries)-1], true
}

func (f *fakeAuditor) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.entries)
}

func requireDB(t *testing.T) {
	t.Helper()
	// Solo DB_TEST_URL, verificata: questi test scrivono record di prova.
	testdb.URL(t)
	if err := db.Open(context.Background()); err != nil {
		t.Skipf("db.Open fallito: %v — test saltato", err)
	}
}

func TestHandleUpsertRelease_LogsAuditEntry(t *testing.T) {
	requireDB(t)
	fa := &fakeAuditor{}
	body, _ := json.Marshal(map[string]any{"release_id": 42, "title": "Test"})
	req := httptest.NewRequest("POST", "/releases", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(audit.WithPostazione(req.Context(), "Cassa"))
	w := httptest.NewRecorder()

	handleUpsertRelease(fa)(w, req)

	if fa.count() == 0 {
		t.Fatal("handleUpsertRelease non ha chiamato auditor.Log")
	}
	e, _ := fa.last()
	if e.Action != audit.UPDATE {
		t.Errorf("action = %q, want UPDATE", e.Action)
	}
	if e.ResourceType != "release" {
		t.Errorf("resource_type = %q, want release", e.ResourceType)
	}
}

func TestHandleUpsertArtista_LogsAuditEntry(t *testing.T) {
	requireDB(t)
	fa := &fakeAuditor{}
	body, _ := json.Marshal(map[string]any{"artist_id": 10, "name": "Artist"})
	req := httptest.NewRequest("POST", "/artists", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(audit.WithPostazione(req.Context(), "Magazzino"))
	w := httptest.NewRecorder()

	handleUpsertArtista(fa)(w, req)

	if fa.count() == 0 {
		t.Fatal("handleUpsertArtista non ha chiamato auditor.Log")
	}
	e, _ := fa.last()
	if e.Action != audit.UPDATE {
		t.Errorf("action = %q, want UPDATE", e.Action)
	}
	if e.ResourceType != "artist" {
		t.Errorf("resource_type = %q, want artist", e.ResourceType)
	}
}

func TestHandleUpsertEtichetta_LogsAuditEntry(t *testing.T) {
	requireDB(t)
	fa := &fakeAuditor{}
	body, _ := json.Marshal(map[string]any{"label_id": 5, "name": "Label"})
	req := httptest.NewRequest("POST", "/labels", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handleUpsertEtichetta(fa)(w, req)

	if fa.count() == 0 {
		t.Fatal("handleUpsertEtichetta non ha chiamato auditor.Log")
	}
	e, _ := fa.last()
	if e.ResourceType != "label" {
		t.Errorf("resource_type = %q, want label", e.ResourceType)
	}
}

// ensureRelease crea la release di prova referenziata dall'inventario (FK),
// così i test non dipendono da dati già presenti nel database.
func ensureRelease(t *testing.T, id int64) {
	t.Helper()
	rel := db.ReleaseCompleto{Release: db.Release{ReleaseID: id, Title: "Test"}}
	if err := db.UpsertReleaseCompleto(context.Background(), rel); err != nil {
		t.Fatalf("prerequisito release %d: %v", id, err)
	}
}

func TestHandleCreateVoceInventario_LogsAuditEntry(t *testing.T) {
	requireDB(t)
	ensureRelease(t, 1)
	fa := &fakeAuditor{}
	body, _ := json.Marshal(map[string]any{"release_id": 1, "qty": 2})
	req := httptest.NewRequest("POST", "/inventory", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handleCreateVoceInventario(fa)(w, req)

	if fa.count() == 0 {
		t.Fatal("handleCreateVoceInventario non ha chiamato auditor.Log")
	}
	e, _ := fa.last()
	if e.Action != audit.UPDATE {
		t.Errorf("action = %q, want UPDATE", e.Action)
	}
	if e.ResourceType != "inventory" {
		t.Errorf("resource_type = %q, want inventory", e.ResourceType)
	}
}

func newRequestWithPathValue(method, path, key, val string, body []byte) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.SetPathValue(key, val)
	return req
}

func TestHandleUpdateVoceInventario_LogsAuditEntry(t *testing.T) {
	requireDB(t)
	ensureRelease(t, 1)
	rid := int64(1)
	id, err := db.CreateVoceInventario(context.Background(), db.VoceInventario{ReleaseID: &rid, Giacenza: 1})
	if err != nil {
		t.Fatalf("prerequisito voce inventario: %v", err)
	}
	idStr := strconv.FormatInt(id, 10)
	fa := &fakeAuditor{}
	body, _ := json.Marshal(map[string]any{"release_id": 1, "qty": 5})
	req := newRequestWithPathValue("PUT", "/inventory/"+idStr, "id", idStr, body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handleUpdateVoceInventario(fa)(w, req)

	if fa.count() == 0 {
		t.Fatal("handleUpdateVoceInventario non ha chiamato auditor.Log")
	}
	e, _ := fa.last()
	if e.Action != audit.UPDATE {
		t.Errorf("action = %q, want UPDATE", e.Action)
	}
	if e.ResourceType != "inventory" {
		t.Errorf("resource_type = %q, want inventory", e.ResourceType)
	}
}
