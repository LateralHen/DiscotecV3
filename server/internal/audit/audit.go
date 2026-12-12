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

type Action string

const (
	UPDATE    Action = "UPDATE"
	DELETE    Action = "DELETE"
	CREATE    Action = "CREATE"
	VENDITA   Action = "VENDITA"
	CARICO    Action = "CARICO"
	RETTIFICA Action = "RETTIFICA"
)

type Entry struct {
	Action       Action
	ResourceType string
	ResourceID   string
	Payload      any
}

// Logger is the interface used by API handlers to record audit entries.
type Logger interface {
	Log(ctx context.Context, e Entry)
}

// Archiver is the interface used by internal endpoints to flush/clear audit files.
type Archiver interface {
	Flush(ctx context.Context) error
	Clear(ctx context.Context) error
}

// Service combines Logger and Archiver — implemented by *Auditor.
type Service interface {
	Logger
	Archiver
}

type Auditor struct {
	logDir string
	pool   *pgxpool.Pool
	mu     sync.Mutex
}

func New(logDir string, pool *pgxpool.Pool) *Auditor {
	return &Auditor{logDir: logDir, pool: pool}
}

type jsonEntry struct {
	LogID        string `json:"log_id"`
	TS           string `json:"ts"`
	Postazione   string `json:"postazione"`
	Action       Action `json:"action"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	Payload      any    `json:"payload"`
}

func (a *Auditor) Log(ctx context.Context, e Entry) {
	postazione := PostazioneFromCtx(ctx)
	entry := jsonEntry{
		LogID:        newUUID(),
		TS:           time.Now().UTC().Format(time.RFC3339),
		Postazione:   postazione,
		Action:       e.Action,
		ResourceType: e.ResourceType,
		ResourceID:   e.ResourceID,
		Payload:      e.Payload,
	}

	data, err := json.Marshal(entry)
	if err != nil {
		log.Printf("[audit] marshal error: %v", err)
		return
	}
	data = append(data, '\n')

	date := time.Now().UTC().Format("2006-01-02")
	path := filepath.Join(a.logDir, "audit-"+date+".log")

	a.mu.Lock()
	defer a.mu.Unlock()

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		log.Printf("[audit] open %s: %v", path, err)
		return
	}
	defer f.Close()

	if _, err := f.Write(data); err != nil {
		log.Printf("[audit] write %s: %v", path, err)
	}
}

// --- context ---

type ctxKey struct{}

func WithPostazione(ctx context.Context, postazione string) context.Context {
	return context.WithValue(ctx, ctxKey{}, postazione)
}

func PostazioneFromCtx(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKey{}).(string); ok && v != "" {
		return v
	}
	return "sconosciuto"
}

// --- middleware ---

func PostazioneMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.Header.Get("X-Postazione")
		if p == "" {
			p = "sconosciuto"
		}
		next.ServeHTTP(w, r.WithContext(WithPostazione(r.Context(), p)))
	})
}

// --- uuid v4 ---

func newUUID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
