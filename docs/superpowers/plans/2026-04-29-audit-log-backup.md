# Audit Log & Backup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implementare un audit log JSONL append-only + scheduler backup automatico (13:00/19:00) con fallback su disco locale quando il disco separato non è disponibile.

**Architecture:** Un package `internal/audit` contiene `Auditor` (scrive JSONL), `Flush`/`Clear` (archivio → DB), e `Scheduler` (goroutine con slot fissi). Un middleware HTTP inietta la postazione nel context. I write handler acquisiscono l'`Auditor` via closure. Il `Scheduler` viene avviato in `main.go` come goroutine.

**Tech Stack:** Go stdlib (`crypto/rand`, `os`, `bufio`, `sync`, `exec`), pgx/v5, net/http

---

## File Map

| Azione | File | Responsabilità |
|--------|------|----------------|
| Modifica | `server/internal/db/schema_postgres.sql` | Aggiunge tabella `audit_log` |
| Crea | `server/internal/audit/audit.go` | Entry, Auditor, Log(), middleware, BackupStatus |
| Crea | `server/internal/audit/archiver.go` | Flush(), Clear(), isDirAccessible() |
| Crea | `server/internal/audit/scheduler.go` | Scheduler, runCycle(), slot timing, pg_dump |
| Crea | `server/internal/audit/audit_test.go` | Test Log(), middleware, Clear() |
| Crea | `server/internal/audit/scheduler_test.go` | Test MissedSlotSince(), NextSlotAfter() |
| Crea | `server/internal/api/audit_internal.go` | Handler /internal/audit/archive e /clear |
| Modifica | `server/internal/api/health.go` | Aggiunge backup_status alla risposta |
| Modifica | `server/internal/api/router.go` | Middleware, Auditor, nuove route |
| Modifica | `server/internal/api/releases.go` | Audit su upsert e delete |
| Modifica | `server/internal/api/artists.go` | Audit su upsert e delete |
| Modifica | `server/internal/api/labels.go` | Audit su upsert e delete |
| Modifica | `server/internal/api/inventory.go` | Audit su create, update, delete |
| Modifica | `server/cmd/server/main.go` | Init Auditor, Scheduler, passa a NewRouter |

---

## Task 1: Schema — tabella audit_log

**Files:**
- Modifica: `server/internal/db/schema_postgres.sql`

- [ ] **Step 1: Aggiungi tabella audit_log in fondo allo schema**

Apri `server/internal/db/schema_postgres.sql` e aggiungi prima degli indici finali:

```sql
CREATE TABLE audit_log (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    log_id        UUID        NOT NULL UNIQUE,
    ts            TIMESTAMPTZ NOT NULL,
    postazione    TEXT        NOT NULL,
    action        TEXT        NOT NULL,   -- 'UPDATE' | 'DELETE'
    resource_type TEXT        NOT NULL,   -- 'release' | 'artist' | 'label' | 'inventory'
    resource_id   TEXT        NOT NULL,
    payload       JSONB       NOT NULL
);

CREATE INDEX ON audit_log(ts);
CREATE INDEX ON audit_log(resource_type, resource_id);
```

- [ ] **Step 2: Commit**

```bash
git add server/internal/db/schema_postgres.sql
git commit -m "feat: add audit_log table to gestionale_db schema"
```

---

## Task 2: Package audit — audit.go

**Files:**
- Crea: `server/internal/audit/audit.go`
- Crea: `server/internal/audit/audit_test.go`

- [ ] **Step 1: Scrivi i test**

```go
// server/internal/audit/audit_test.go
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

	"discotec/server/internal/audit"
)

func TestLog_WritesJSONL(t *testing.T) {
	dir := t.TempDir()
	a := audit.New(dir, nil)
	defer a.Close()

	ctx := audit.WithPostazione(context.Background(), "Cassa")
	a.Log(ctx, audit.Entry{
		Action:       audit.Update,
		ResourceType: "release",
		ResourceID:   "42",
		Payload:      map[string]string{"title": "Dark Side"},
	})
	a.Close()

	files, _ := filepath.Glob(filepath.Join(dir, "audit-*.log"))
	if len(files) != 1 {
		t.Fatalf("expected 1 log file, got %d", len(files))
	}
	data, _ := os.ReadFile(files[0])
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &entry); err != nil {
		t.Fatalf("JSON non valido: %v", err)
	}
	if entry["postazione"] != "Cassa" {
		t.Errorf("postazione: got %v", entry["postazione"])
	}
	if entry["action"] != "UPDATE" {
		t.Errorf("action: got %v", entry["action"])
	}
	if entry["resource_type"] != "release" {
		t.Errorf("resource_type: got %v", entry["resource_type"])
	}
	if entry["log_id"] == nil || entry["log_id"] == "" {
		t.Error("log_id deve essere presente e non vuoto")
	}
}

func TestLog_Noop_EmptyDir(t *testing.T) {
	a := audit.New("", nil)
	defer a.Close()
	// Non deve andare in panic con logDir vuoto
	a.Log(context.Background(), audit.Entry{
		Action:       audit.Update,
		ResourceType: "release",
		ResourceID:   "1",
		Payload:      nil,
	})
}

func TestPostazioneMiddleware(t *testing.T) {
	handler := audit.PostazioneMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(audit.PostazioneFromCtx(r.Context())))
	}))

	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Postazione", "Magazzino")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Body.String() != "Magazzino" {
		t.Errorf("got %q, want Magazzino", w.Body.String())
	}
}

func TestPostazioneMiddleware_Default(t *testing.T) {
	handler := audit.PostazioneMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(audit.PostazioneFromCtx(r.Context())))
	}))

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Body.String() != "sconosciuto" {
		t.Errorf("got %q, want sconosciuto", w.Body.String())
	}
}
```

- [ ] **Step 2: Esegui i test per verificare che falliscano**

```bash
cd server && GOWORK=off go test ./internal/audit/... 2>&1 | head -5
```

Expected: errore di compilazione "package not found".

- [ ] **Step 3: Crea audit.go**

```go
// server/internal/audit/audit.go
package audit

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Action rappresenta il tipo di operazione loggata.
type Action string

const (
	Update Action = "UPDATE"
	Delete Action = "DELETE"
)

// Entry è il dato che il chiamante passa a Log().
// log_id, ts e postazione vengono aggiunti automaticamente da Log().
type Entry struct {
	Action       Action
	ResourceType string
	ResourceID   string
	Payload      any
}

// logEntry è la struttura serializzata nel file JSONL.
type logEntry struct {
	LogID        string `json:"log_id"`
	Ts           string `json:"ts"`
	Postazione   string `json:"postazione"`
	Action       string `json:"action"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	Payload      any    `json:"payload"`
}

// BackupStatus viene letto dall'handler GET /health.
type BackupStatus struct {
	Status       string    `json:"backup_status"` // "ok" | "degraded" | "unknown"
	LastBackup   time.Time `json:"last_backup,omitempty"`
	FallbackSize int       `json:"fallback_size"`
}

// Auditor scrive le entry audit nel file JSONL del giorno corrente.
// Thread-safe.
type Auditor struct {
	logDir      string
	pool        *pgxpool.Pool
	mu          sync.Mutex
	current     *os.File
	currentDate string

	statusMu sync.RWMutex
	status   BackupStatus
}

// New crea un Auditor. pool può essere nil se si usano solo Log() e Clear().
// Se logDir è vuoto, Log() è un no-op.
func New(logDir string, pool *pgxpool.Pool) *Auditor {
	return &Auditor{
		logDir: logDir,
		pool:   pool,
		status: BackupStatus{Status: "unknown"},
	}
}

// Log scrive una entry nel file JSONL del giorno corrente.
// Legge la postazione dal context. Genera log_id e ts automaticamente.
// Non blocca mai: se la scrittura fallisce, logga l'errore su stderr.
func (a *Auditor) Log(ctx context.Context, e Entry) {
	if a.logDir == "" {
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	today := time.Now().UTC().Format("2006-01-02")
	if a.current == nil || a.currentDate != today {
		if a.current != nil {
			a.current.Close()
		}
		path := filepath.Join(a.logDir, "audit-"+today+".log")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			log.Printf("[audit] apertura file fallita: %v", err)
			return
		}
		a.current = f
		a.currentDate = today
	}

	le := logEntry{
		LogID:        newUUID(),
		Ts:           time.Now().UTC().Format(time.RFC3339),
		Postazione:   PostazioneFromCtx(ctx),
		Action:       string(e.Action),
		ResourceType: e.ResourceType,
		ResourceID:   e.ResourceID,
		Payload:      e.Payload,
	}

	data, err := json.Marshal(le)
	if err != nil {
		log.Printf("[audit] marshal fallito: %v", err)
		return
	}
	if _, err := a.current.Write(append(data, '\n')); err != nil {
		log.Printf("[audit] scrittura fallita: %v", err)
	}
}

// Close chiude il file corrente. Da chiamare in defer nei test o al shutdown.
func (a *Auditor) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current != nil {
		a.current.Close()
		a.current = nil
		a.currentDate = ""
	}
}

// SetBackupStatus aggiorna lo stato backup (chiamato dallo Scheduler).
func (a *Auditor) SetBackupStatus(s BackupStatus) {
	a.statusMu.Lock()
	a.status = s
	a.statusMu.Unlock()
}

// GetBackupStatus ritorna lo stato corrente (chiamato dall'handler /health).
func (a *Auditor) GetBackupStatus() BackupStatus {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.status
}

// newUUID genera un UUID v4 usando crypto/rand.
func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("audit: rand.Read: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// ─── Middleware ───────────────────────────────────────────────────────────────

type ctxKey struct{}

// PostazioneMiddleware legge l'header X-Postazione e lo inietta nel context.
func PostazioneMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.Header.Get("X-Postazione")
		if p == "" {
			p = "sconosciuto"
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// PostazioneFromCtx estrae la postazione dal context.
func PostazioneFromCtx(ctx context.Context) string {
	if p, ok := ctx.Value(ctxKey{}).(string); ok {
		return p
	}
	return "sconosciuto"
}

// WithPostazione inietta la postazione nel context (usato nei test).
func WithPostazione(ctx context.Context, postazione string) context.Context {
	return context.WithValue(ctx, ctxKey{}, postazione)
}
```

- [ ] **Step 4: Esegui i test**

```bash
cd server && GOWORK=off go test ./internal/audit/... -v -run "TestLog|TestPostazione" 2>&1
```

Expected: PASS su tutti i test del task.

- [ ] **Step 5: Commit**

```bash
git add server/internal/audit/audit.go server/internal/audit/audit_test.go
git commit -m "feat: add Auditor core — Log(), middleware, BackupStatus"
```

---

## Task 3: Archiver — archiver.go

**Files:**
- Crea: `server/internal/audit/archiver.go`
- Modifica: `server/internal/audit/audit_test.go` (aggiunge TestClear)

- [ ] **Step 1: Aggiungi TestClear ad audit_test.go**

Aggiungi in fondo ad `audit_test.go`:

```go
func TestClear(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"audit-2026-04-27.log", "audit-2026-04-28.log"} {
		os.WriteFile(filepath.Join(dir, name), []byte(`{"log_id":"x"}`+"\n"), 0644)
	}

	a := audit.New(dir, nil)
	if err := a.Clear(context.Background()); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("expected 0 files, got %d", len(entries))
	}
}

func TestIsDirAccessible_Exists(t *testing.T) {
	dir := t.TempDir()
	if !audit.IsDirAccessible(dir) {
		t.Error("directory esistente deve essere accessibile")
	}
}

func TestIsDirAccessible_Missing(t *testing.T) {
	if audit.IsDirAccessible("/percorso/che/non/esiste/mai") {
		t.Error("directory inesistente non deve essere accessibile")
	}
}
```

- [ ] **Step 2: Crea archiver.go**

```go
// server/internal/audit/archiver.go
package audit

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Flush legge tutti i file JSONL in logDir e inserisce le entry nella
// tabella audit_log del DB. Idempotente: ON CONFLICT (log_id) DO NOTHING.
// Chiude il file corrente prima di leggere per garantire la flush su disco.
func (a *Auditor) Flush(ctx context.Context) error {
	if a.pool == nil {
		return fmt.Errorf("audit Flush: pool non inizializzato")
	}

	// Chiudi il file corrente per garantire che tutti i dati siano su disco.
	a.mu.Lock()
	if a.current != nil {
		a.current.Close()
		a.current = nil
		a.currentDate = ""
	}
	a.mu.Unlock()

	entries, err := os.ReadDir(a.logDir)
	if err != nil {
		return fmt.Errorf("audit Flush: ReadDir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		path := filepath.Join(a.logDir, entry.Name())
		if err := a.flushFile(ctx, path); err != nil {
			return fmt.Errorf("audit Flush %s: %w", entry.Name(), err)
		}
	}
	return nil
}

func (a *Auditor) flushFile(ctx context.Context, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var le logEntry
		if err := json.Unmarshal(line, &le); err != nil {
			log.Printf("[audit] riga non valida in %s: %v", path, err)
			continue
		}
		ts, err := time.Parse(time.RFC3339, le.Ts)
		if err != nil {
			log.Printf("[audit] timestamp non valido %q: %v", le.Ts, err)
			continue
		}
		payloadJSON, err := json.Marshal(le.Payload)
		if err != nil {
			log.Printf("[audit] payload marshal: %v", err)
			continue
		}
		_, err = a.pool.Exec(ctx, `
			INSERT INTO audit_log (log_id, ts, postazione, action, resource_type, resource_id, payload)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (log_id) DO NOTHING
		`, le.LogID, ts, le.Postazione, le.Action, le.ResourceType, le.ResourceID, payloadJSON)
		if err != nil {
			return fmt.Errorf("insert audit_log: %w", err)
		}
	}
	return scanner.Err()
}

// Clear elimina tutti i file .log in logDir.
// Va chiamato solo dopo che Flush + pg_dump sono andati a buon fine.
func (a *Auditor) Clear(_ context.Context) error {
	a.mu.Lock()
	if a.current != nil {
		a.current.Close()
		a.current = nil
		a.currentDate = ""
	}
	a.mu.Unlock()

	entries, err := os.ReadDir(a.logDir)
	if err != nil {
		return fmt.Errorf("audit Clear: ReadDir: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		if err := os.Remove(filepath.Join(a.logDir, entry.Name())); err != nil {
			log.Printf("[audit] Clear: rimozione %s fallita: %v", entry.Name(), err)
		}
	}
	return nil
}

// IsDirAccessible verifica che la directory esista e sia scrivibile.
// Esportata per i test.
func IsDirAccessible(dir string) bool {
	if dir == "" {
		return false
	}
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}
```

- [ ] **Step 3: Esegui i test**

```bash
cd server && GOWORK=off go test ./internal/audit/... -v 2>&1
```

Expected: PASS su tutti i test (Log, middleware, Clear, IsDirAccessible).

- [ ] **Step 4: Commit**

```bash
git add server/internal/audit/archiver.go server/internal/audit/audit_test.go
git commit -m "feat: add Flush(), Clear(), IsDirAccessible()"
```

---

## Task 4: Scheduler — scheduler.go

**Files:**
- Crea: `server/internal/audit/scheduler.go`
- Crea: `server/internal/audit/scheduler_test.go`

- [ ] **Step 1: Scrivi i test del scheduler**

```go
// server/internal/audit/scheduler_test.go
package audit_test

import (
	"testing"
	"time"

	"discotec/server/internal/audit"
)

func TestNextSlotAfter_Morning(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 4, 29, 10, 0, 0, 0, loc)
	got := audit.NextSlotAfter(now)
	want := time.Date(2026, 4, 29, 13, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNextSlotAfter_BetweenSlots(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 4, 29, 15, 0, 0, 0, loc)
	got := audit.NextSlotAfter(now)
	want := time.Date(2026, 4, 29, 19, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestNextSlotAfter_AfterLastSlot(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 4, 29, 20, 0, 0, 0, loc)
	got := audit.NextSlotAfter(now)
	want := time.Date(2026, 4, 30, 13, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMissedSlotSince_TodayMissed(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 4, 29, 15, 0, 0, 0, loc)
	lastBackup := time.Date(2026, 4, 28, 19, 0, 0, 0, loc)

	slot, missed := audit.MissedSlotSince(now, lastBackup)
	if !missed {
		t.Fatal("expected missed slot")
	}
	want := time.Date(2026, 4, 29, 13, 0, 0, 0, loc)
	if !slot.Equal(want) {
		t.Errorf("slot: got %v, want %v", slot, want)
	}
}

func TestMissedSlotSince_NoMissed(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 4, 29, 14, 0, 0, 0, loc)
	lastBackup := time.Date(2026, 4, 29, 13, 5, 0, 0, loc)

	_, missed := audit.MissedSlotSince(now, lastBackup)
	if missed {
		t.Fatal("expected no missed slot")
	}
}

func TestMissedSlotSince_ZeroLastBackup(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 4, 29, 15, 0, 0, 0, loc)

	slot, missed := audit.MissedSlotSince(now, time.Time{})
	if !missed {
		t.Fatal("expected missed slot with zero lastBackup")
	}
	// Il primo slot passato oggi è 13:00
	want := time.Date(2026, 4, 29, 13, 0, 0, 0, loc)
	if !slot.Equal(want) {
		t.Errorf("slot: got %v, want %v", slot, want)
	}
}

func TestMissedSlotSince_BeforeAnySlot(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, 4, 29, 10, 0, 0, 0, loc) // prima di qualsiasi slot

	_, missed := audit.MissedSlotSince(now, time.Time{})
	if missed {
		t.Fatal("expected no missed slot before 13:00")
	}
}
```

- [ ] **Step 2: Esegui i test per verificare che falliscano**

```bash
cd server && GOWORK=off go test ./internal/audit/... -run "TestNextSlot|TestMissedSlot" 2>&1
```

Expected: errore di compilazione (funzioni non ancora definite).

- [ ] **Step 3: Crea scheduler.go**

```go
// server/internal/audit/scheduler.go
package audit

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// backupSlots sono gli orari (ore intera, UTC locale) in cui scatta il backup.
var backupSlots = []int{13, 19}

// BackupConfig contiene la configurazione del ciclo di backup.
type BackupConfig struct {
	BackupDir   string // disco separato — destinazione principale
	FallbackDir string // disco primario — destinazione di emergenza
	PgDumpBin   string // default: "pg_dump"
	PgDumpConn  string // DSN PostgreSQL per pg_dump
}

// Scheduler esegue il ciclo backup ai due slot giornalieri.
type Scheduler struct {
	auditor *Auditor
	cfg     BackupConfig
}

// NewScheduler crea lo Scheduler. Non avvia alcuna goroutine.
func NewScheduler(a *Auditor, cfg BackupConfig) *Scheduler {
	return &Scheduler{auditor: a, cfg: cfg}
}

// Start avvia la goroutine di scheduling. Ritorna subito.
// La goroutine termina quando ctx viene cancellato.
func (s *Scheduler) Start(ctx context.Context) {
	go func() {
		lastBackup := s.readLastBackupTime()
		if _, missed := MissedSlotSince(time.Now(), lastBackup); missed {
			log.Println("[backup] slot saltato rilevato all'avvio — eseguo backup immediato")
			s.runCycle(ctx)
		}

		for {
			next := NextSlotAfter(time.Now())
			log.Printf("[backup] prossimo slot alle %s", next.Format("15:04"))
			select {
			case <-time.After(time.Until(next)):
				s.runCycle(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (s *Scheduler) runCycle(ctx context.Context) {
	log.Println("[backup] avvio ciclo backup")

	// Se il disco separato è tornato disponibile, migra i file in fallback.
	if IsDirAccessible(s.cfg.BackupDir) {
		s.migrateFallback()
	}

	degraded := !IsDirAccessible(s.cfg.BackupDir)
	destDir := s.cfg.BackupDir
	if degraded {
		destDir = s.cfg.FallbackDir
		log.Printf("[backup] disco separato non disponibile — uso fallback: %s", destDir)
		if err := os.MkdirAll(destDir, 0755); err != nil {
			log.Printf("[backup] impossibile creare fallback dir: %v", err)
			s.auditor.SetBackupStatus(BackupStatus{Status: "degraded", FallbackSize: s.fallbackSize()})
			return
		}
	}

	// 1. Flush file JSONL → tabella audit_log
	if err := s.auditor.Flush(ctx); err != nil {
		log.Printf("[backup] flush audit fallito: %v", err)
		s.auditor.SetBackupStatus(BackupStatus{Status: "degraded", FallbackSize: s.fallbackSize()})
		return
	}

	// 2. pg_dump
	filename := "backup-" + time.Now().Format("20060102-1504") + ".sql"
	outPath := filepath.Join(destDir, filename)
	if err := s.pgDump(ctx, outPath); err != nil {
		log.Printf("[backup] pg_dump fallito: %v", err)
		os.Remove(outPath) // rimuovi file parziale
		s.auditor.SetBackupStatus(BackupStatus{Status: "degraded", FallbackSize: s.fallbackSize()})
		return
	}
	log.Printf("[backup] pg_dump completato: %s", outPath)

	// 3. Se non degraded: azzera i file JSONL e aggiorna il marker
	if !degraded {
		if err := s.auditor.Clear(ctx); err != nil {
			log.Printf("[backup] clear audit fallito: %v", err)
		}
		s.writeLastBackupTime(time.Now())
		s.auditor.SetBackupStatus(BackupStatus{
			Status:     "ok",
			LastBackup: time.Now(),
		})
		log.Println("[backup] ciclo completato con successo")
	} else {
		// I file JSONL restano sul disco separato (non cancellare)
		s.auditor.SetBackupStatus(BackupStatus{
			Status:       "degraded",
			FallbackSize: s.fallbackSize(),
		})
		log.Println("[backup] ciclo completato in modalità fallback — file JSONL mantenuti")
	}
}

func (s *Scheduler) pgDump(ctx context.Context, outPath string) error {
	bin := s.cfg.PgDumpBin
	if bin == "" {
		bin = "pg_dump"
	}
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin,
		"--dbname", s.cfg.PgDumpConn,
		"--file", outPath,
		"--format", "plain",
	)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w — %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

func (s *Scheduler) migrateFallback() {
	entries, err := os.ReadDir(s.cfg.FallbackDir)
	if err != nil || len(entries) == 0 {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		src := filepath.Join(s.cfg.FallbackDir, e.Name())
		dst := filepath.Join(s.cfg.BackupDir, e.Name())
		if err := copyFile(src, dst); err != nil {
			log.Printf("[backup] migrazione fallback %s: %v", e.Name(), err)
			continue
		}
		os.Remove(src)
		log.Printf("[backup] migrato da fallback: %s", e.Name())
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func (s *Scheduler) readLastBackupTime() time.Time {
	data, err := os.ReadFile(s.markerPath())
	if err != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	if err != nil {
		return time.Time{}
	}
	return t
}

func (s *Scheduler) writeLastBackupTime(t time.Time) {
	os.WriteFile(s.markerPath(), []byte(t.UTC().Format(time.RFC3339)), 0644) //nolint:errcheck
}

func (s *Scheduler) markerPath() string {
	return filepath.Join(s.cfg.BackupDir, "last-backup.txt")
}

func (s *Scheduler) fallbackSize() int {
	entries, err := os.ReadDir(s.cfg.FallbackDir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

// ─── Funzioni di timing (esportate per i test) ────────────────────────────────

// NextSlotAfter ritorna il prossimo slot backup dopo t.
func NextSlotAfter(t time.Time) time.Time {
	for _, h := range backupSlots {
		candidate := time.Date(t.Year(), t.Month(), t.Day(), h, 0, 0, 0, t.Location())
		if candidate.After(t) {
			return candidate
		}
	}
	tomorrow := t.AddDate(0, 0, 1)
	return time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), backupSlots[0], 0, 0, 0, t.Location())
}

// MissedSlotSince ritorna lo slot più recente avvenuto dopo `since` e prima di `now`.
// Se nessuno slot è stato saltato, ritorna (zero, false).
func MissedSlotSince(now time.Time, since time.Time) (time.Time, bool) {
	// Controlla i due giorni recenti (oggi e ieri) in ordine inverso per trovare il più recente
	for daysBack := 0; daysBack <= 1; daysBack++ {
		day := now.AddDate(0, 0, -daysBack)
		for i := len(backupSlots) - 1; i >= 0; i-- {
			slot := time.Date(day.Year(), day.Month(), day.Day(), backupSlots[i], 0, 0, 0, now.Location())
			if slot.Before(now) && slot.After(since) {
				return slot, true
			}
		}
	}
	return time.Time{}, false
}
```

- [ ] **Step 4: Esegui i test**

```bash
cd server && GOWORK=off go test ./internal/audit/... -v 2>&1
```

Expected: PASS su tutti i test inclusi TestNextSlot* e TestMissedSlot*.

- [ ] **Step 5: Commit**

```bash
git add server/internal/audit/scheduler.go server/internal/audit/scheduler_test.go
git commit -m "feat: add backup scheduler with 13:00/19:00 slots and fallback"
```

---

## Task 5: Endpoint interni audit

**Files:**
- Crea: `server/internal/api/audit_internal.go`

- [ ] **Step 1: Crea audit_internal.go**

```go
// server/internal/api/audit_internal.go
package api

import (
	"log"
	"net"
	"net/http"

	"discotec/server/internal/audit"
)

func handleAuditArchive(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLocalhost(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := a.Flush(r.Context()); err != nil {
			log.Printf("[audit/archive] flush fallito: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleAuditClear(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isLocalhost(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if err := a.Clear(r.Context()); err != nil {
			log.Printf("[audit/clear] clear fallito: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func isLocalhost(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	return host == "127.0.0.1" || host == "::1"
}
```

- [ ] **Step 2: Verifica compilazione**

```bash
cd server && GOWORK=off go build ./internal/api/... 2>&1
```

Expected: compila senza errori.

- [ ] **Step 3: Commit**

```bash
git add server/internal/api/audit_internal.go
git commit -m "feat: add /internal/audit/archive and /internal/audit/clear endpoints"
```

---

## Task 6: Health endpoint — backup status

**Files:**
- Modifica: `server/internal/api/health.go`

- [ ] **Step 1: Sostituisci health.go**

```go
// server/internal/api/health.go
package api

import (
	"net/http"
	"time"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

type healthResponse struct {
	TotalConns    int32     `json:"total_conns"`
	IdleConns     int32     `json:"idle_conns"`
	AcquiredConns int32     `json:"acquired_conns"`
	MaxConns      int32     `json:"max_conns"`
	BackupStatus  string    `json:"backup_status"`
	LastBackup    time.Time `json:"last_backup,omitempty"`
	FallbackSize  int       `json:"fallback_size"`
}

func handleHealth(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		stats := db.GetStats()
		bs := a.GetBackupStatus()
		writeJSON(w, http.StatusOK, healthResponse{
			TotalConns:    stats.TotalConns,
			IdleConns:     stats.IdleConns,
			AcquiredConns: stats.AcquiredConns,
			MaxConns:      stats.MaxConns,
			BackupStatus:  bs.Status,
			LastBackup:    bs.LastBackup,
			FallbackSize:  bs.FallbackSize,
		})
	}
}
```

- [ ] **Step 2: Verifica compilazione**

```bash
cd server && GOWORK=off go build ./internal/api/... 2>&1
```

Expected: errore su router.go perché handleHealth ora richiede un argomento. Normale, si risolve nel Task 7.

- [ ] **Step 3: Commit**

```bash
git add server/internal/api/health.go
git commit -m "feat: add backup_status to GET /health"
```

---

## Task 7: Wire up — router.go e main.go

**Files:**
- Modifica: `server/internal/api/router.go`
- Modifica: `server/cmd/server/main.go`

- [ ] **Step 1: Sostituisci router.go**

```go
// server/internal/api/router.go
package api

import (
	"net/http"

	"discotec/server/internal/audit"
	"discotec/server/internal/services"
)

func NewRouter(svc *services.LookupService, a *audit.Auditor) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handleHealth(a))

	// Releases
	mux.HandleFunc("GET /releases", handleListReleases)
	mux.HandleFunc("GET /releases/{id}", handleGetRelease)
	mux.HandleFunc("POST /releases", handleUpsertRelease(a))
	mux.HandleFunc("DELETE /releases/{id}", handleDeleteRelease(a))

	// Inventario
	mux.HandleFunc("GET /inventory", handleListInventario)
	mux.HandleFunc("GET /inventory/{id}", handleGetVoceInventario)
	mux.HandleFunc("POST /inventory", handleCreateVoceInventario(a))
	mux.HandleFunc("PUT /inventory/{id}", handleUpdateVoceInventario(a))
	mux.HandleFunc("DELETE /inventory/{id}", handleDeleteVoceInventario(a))

	// Artisti
	mux.HandleFunc("GET /artists", handleListArtisti)
	mux.HandleFunc("GET /artists/{id}", handleGetArtista)
	mux.HandleFunc("POST /artists", handleUpsertArtista(a))
	mux.HandleFunc("DELETE /artists/{id}", handleDeleteArtista(a))

	// Etichette
	mux.HandleFunc("GET /labels", handleListEtichette)
	mux.HandleFunc("GET /labels/{id}", handleGetEtichetta)
	mux.HandleFunc("POST /labels", handleUpsertEtichetta(a))
	mux.HandleFunc("DELETE /labels/{id}", handleDeleteEtichetta(a))

	// Ricerca
	mux.HandleFunc("GET /search", handleSearch(svc))

	// Interno
	mux.HandleFunc("POST /internal/discogs-updated", handleDiscogsUpdated)
	mux.HandleFunc("POST /internal/audit/archive", handleAuditArchive(a))
	mux.HandleFunc("POST /internal/audit/clear", handleAuditClear(a))

	return audit.PostazioneMiddleware(mux)
}
```

- [ ] **Step 2: Sostituisci main.go**

```go
// server/cmd/server/main.go
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"discotec/server/internal/api"
	"discotec/server/internal/audit"
	"discotec/server/internal/db"
	"discotec/server/internal/discogs"
	"discotec/server/internal/services"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := db.Open(ctx); err != nil {
		log.Fatalf("[main] DB: %v", err)
	}
	defer db.Close()

	if err := db.OpenDiscogs(ctx); err != nil {
		log.Printf("[main] discogs DB: %v", err)
	}

	// Audit + backup
	auditor := audit.New(os.Getenv("AUDIT_LOG_DIR"), db.GestionalePool)

	backupDir := os.Getenv("BACKUP_DIR")
	if backupDir != "" {
		sched := audit.NewScheduler(auditor, audit.BackupConfig{
			BackupDir:   backupDir,
			FallbackDir: os.Getenv("BACKUP_DIR_FALLBACK"),
			PgDumpBin:   os.Getenv("PG_DUMP_BIN"),
			PgDumpConn:  firstNonEmpty(os.Getenv("PG_DUMP_CONN"), os.Getenv("DB_URL")),
		})
		sched.Start(ctx)
	} else {
		log.Println("[main] BACKUP_DIR non impostata — scheduler backup disabilitato")
	}

	// Lookup service
	var discogsDBStore services.ReleaseSearcher
	if db.DiscogsPool != nil {
		discogsDBStore = services.DiscogsDBStore{}
	}
	var discogsAPIStore services.ReleaseSearcher
	if apiClient := discogs.New(); apiClient != nil {
		discogsAPIStore = apiClient
	}
	lookupSvc := services.NewLookupService(
		services.GestionaleStore{},
		discogsDBStore,
		discogsAPIStore,
	)

	addr := os.Getenv("SERVER_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      api.NewRouter(lookupSvc, auditor),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("[main] in ascolto su %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[main] ListenAndServe: %v", err)
		}
	}()

	go spawnImporter(ctx)

	<-ctx.Done()
	log.Println("[main] shutdown in corso...")
	auditor.Close()
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		log.Printf("[main] shutdown: %v", err)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func findImportBin() string {
	if bin := os.Getenv("DISCOGS_IMPORT_BIN"); bin != "" {
		return bin
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "discogs-import")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "discogs-import"
}

func spawnImporter(ctx context.Context) {
	bin := findImportBin()
	backoffs := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}
	attempt := 0

	for ctx.Err() == nil {
		cmd := exec.Command(bin)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Start(); err != nil {
			log.Printf("[importer] avvio fallito: %v", err)
		} else {
			log.Printf("[importer] avviato (pid %d)", cmd.Process.Pid)
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()

			select {
			case err := <-done:
				if ctx.Err() != nil {
					return
				}
				log.Printf("[importer] uscito: %v", err)
			case <-ctx.Done():
				cmd.Process.Signal(syscall.SIGTERM)
				<-done
				return
			}
		}

		backoff := backoffs[min(attempt, len(backoffs)-1)]
		attempt++
		log.Printf("[importer] riavvio in %v", backoff)

		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
	}
}
```

- [ ] **Step 3: Verifica compilazione**

```bash
cd server && GOWORK=off go build ./... 2>&1
```

Expected: errori sugli handler releases/artists/labels/inventory — normal, si risolvono nei task successivi.

- [ ] **Step 4: Commit parziale (solo router e main)**

```bash
git add server/internal/api/router.go server/cmd/server/main.go
git commit -m "feat: wire Auditor, middleware, Scheduler into router and main"
```

---

## Task 8: Handler integration — releases, artists, labels

**Files:**
- Modifica: `server/internal/api/releases.go`
- Modifica: `server/internal/api/artists.go`
- Modifica: `server/internal/api/labels.go`

- [ ] **Step 1: Sostituisci releases.go**

```go
// server/internal/api/releases.go
package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

func handleListReleases(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := db.ListReleaseFiltro{
		Title:   q.Get("title"),
		Country: q.Get("country"),
	}
	if v := q.Get("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v := q.Get("offset"); v != "" {
		f.Offset, _ = strconv.Atoi(v)
	}
	releases, err := db.ListReleases(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, releases)
}

func handleGetRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	rc, err := db.GetReleaseCompleto(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rc)
}

func handleUpsertRelease(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var rc db.ReleaseCompleto
		if err := readJSON(r, &rc); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		if err := db.UpsertReleaseCompleto(r.Context(), rc); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Update,
			ResourceType: "release",
			ResourceID:   strconv.FormatInt(rc.ReleaseID, 10),
			Payload:      rc,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteRelease(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		rc, err := db.GetReleaseCompleto(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := db.DeleteRelease(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Delete,
			ResourceType: "release",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      rc,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
```

- [ ] **Step 2: Sostituisci artists.go**

```go
// server/internal/api/artists.go
package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

func handleListArtisti(w http.ResponseWriter, r *http.Request) {
	artists, err := db.ListArtists(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, artists)
}

func handleGetArtista(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	a, err := db.GetArtist(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func handleUpsertArtista(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var artist db.Artist
		if err := readJSON(r, &artist); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		if err := db.UpsertArtist(r.Context(), artist); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Update,
			ResourceType: "artist",
			ResourceID:   strconv.FormatInt(artist.ArtistID, 10),
			Payload:      artist,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteArtista(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		artist, err := db.GetArtist(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := db.DeleteArtist(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Delete,
			ResourceType: "artist",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      artist,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
```

- [ ] **Step 3: Sostituisci labels.go**

```go
// server/internal/api/labels.go
package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

func handleListEtichette(w http.ResponseWriter, r *http.Request) {
	labels, err := db.ListLabels(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, labels)
}

func handleGetEtichetta(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	l, err := db.GetLabel(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func handleUpsertEtichetta(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var label db.Label
		if err := readJSON(r, &label); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		if err := db.UpsertLabel(r.Context(), label); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Update,
			ResourceType: "label",
			ResourceID:   strconv.FormatInt(label.LabelID, 10),
			Payload:      label,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteEtichetta(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		label, err := db.GetLabel(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := db.DeleteLabel(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Delete,
			ResourceType: "label",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      label,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
```

- [ ] **Step 4: Verifica compilazione**

```bash
cd server && GOWORK=off go build ./... 2>&1
```

Expected: errore solo su inventory.go (handler non ancora aggiornati).

- [ ] **Step 5: Commit**

```bash
git add server/internal/api/releases.go server/internal/api/artists.go server/internal/api/labels.go
git commit -m "feat: add audit logging to release, artist, label write handlers"
```

---

## Task 9: Handler integration — inventory

**Files:**
- Modifica: `server/internal/api/inventory.go`

- [ ] **Step 1: Sostituisci inventory.go**

```go
// server/internal/api/inventory.go
package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

func handleListInventario(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := db.InventarioFiltro{
		Cliente:         q.Get("cliente"),
		SoloDisponibili: q.Get("disponibili") == "1" || q.Get("disponibili") == "true",
	}
	if v := q.Get("release_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.ReleaseID = &id
		}
	}
	if v := q.Get("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v := q.Get("offset"); v != "" {
		f.Offset, _ = strconv.Atoi(v)
	}
	voci, err := db.ListInventario(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, voci)
}

func handleGetVoceInventario(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	voce, err := db.GetVoceInventario(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, voce)
}

func handleCreateVoceInventario(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v db.VoceInventario
		if err := readJSON(r, &v); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		id, err := db.CreateVoceInventario(r.Context(), v)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		v.TmpID = id // completa il payload con l'ID generato dal DB
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Update,
			ResourceType: "inventory",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      v,
		})
		writeJSON(w, http.StatusCreated, struct {
			TmpID int64 `json:"tmp_id"`
		}{TmpID: id})
	}
}

func handleUpdateVoceInventario(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		var v db.VoceInventario
		if err := readJSON(r, &v); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		v.TmpID = id
		if err := db.UpdateVoceInventario(r.Context(), v); err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Update,
			ResourceType: "inventory",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      v,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteVoceInventario(a *audit.Auditor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		voce, err := db.GetVoceInventario(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := db.DeleteVoceInventario(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.Log(r.Context(), audit.Entry{
			Action:       audit.Delete,
			ResourceType: "inventory",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      voce,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
```

- [ ] **Step 2: Verifica compilazione completa**

```bash
cd server && GOWORK=off go build ./... 2>&1
```

Expected: compila senza errori.

- [ ] **Step 3: Esegui tutti i test**

```bash
cd server && GOWORK=off go test ./... -v -count=1 2>&1
```

Expected: PASS su tutti i test unitari (audit package + services package). I test DB richiedono DB_URL.

- [ ] **Step 4: Commit finale**

```bash
git add server/internal/api/inventory.go
git commit -m "feat: add audit logging to inventory write handlers"
```

---

## Self-Review

### Copertura requisiti spec

| Requisito | Task |
|-----------|------|
| Entry JSONL con log_id, ts, postazione, action, payload | Task 2 |
| Rotazione file giornaliera | Task 2 (Log apre nuovo file per data) |
| Middleware X-Postazione | Task 2 |
| Tabella audit_log con UNIQUE log_id | Task 1 |
| Flush idempotente (ON CONFLICT DO NOTHING) | Task 3 |
| Clear file dopo backup OK | Task 3 + Task 4 |
| Slot 13:00 e 19:00 | Task 4 |
| Startup check slot saltati | Task 4 |
| Fallback su disco locale | Task 4 |
| Migrazione fallback → disco separato | Task 4 |
| Endpoint /internal/audit/archive | Task 5 |
| Endpoint /internal/audit/clear | Task 5 |
| GET /health con backup_status | Task 6 |
| Audit su releases (upsert + delete) | Task 8 |
| Audit su artists (upsert + delete) | Task 8 |
| Audit su labels (upsert + delete) | Task 8 |
| Audit su inventory (create + update + delete) | Task 9 |
| AUDIT_LOG_DIR, BACKUP_DIR, BACKUP_DIR_FALLBACK, PG_DUMP_BIN, PG_DUMP_CONN in .env | Task 7 (main.go) |
