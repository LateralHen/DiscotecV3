# Audit Log & Backup — Design Document

**Data:** 2026-04-29
**Scope:** server — `internal/audit`, scheduler backup, endpoint interni

---

## Obiettivo

Tracciare tutte le operazioni di scrittura sul gestionale (inventory + catalogo) in modo da poter:

1. **Ricostruire il DB** partendo da un pg_dump + replay dei log audit
2. **Avere uno storico consultabile** di chi ha fatto cosa e quando
3. **Fare backup automatici** senza dipendere da cron esterni (il server è spento fuori orario)

---

## Infrastruttura disco

```
Disco primario:   PostgreSQL DB  +  BACKUP_DIR_FALLBACK (emergenza)
Disco separato:   File JSONL audit  +  pg_dump  +  last-backup.txt
```

Il disco separato è il punto di sicurezza principale. I file JSONL vengono scritti in real time sul disco separato. Il pg_dump viene depositato sullo stesso disco.

**Variabili `.env` aggiuntive:**

```
AUDIT_LOG_DIR=/percorso/disco/separato/audit
BACKUP_DIR=/percorso/disco/separato/backup
BACKUP_DIR_FALLBACK=/var/discotec/backup-fallback
PG_DUMP_BIN=pg_dump          # opzionale, default pg_dump
PG_DUMP_CONN=postgres://...  # connessione per pg_dump (può coincidere con DB_URL)
```

---

## Struttura entry audit

Ogni entry è una riga JSONL (una per riga, append-only):

```json
{
  "log_id":        "550e8400-e29b-41d4-a716-446655440000",
  "ts":            "2026-04-29T16:45:03Z",
  "postazione":    "Cassa",
  "action":        "UPDATE",
  "resource_type": "release",
  "resource_id":   "555001",
  "payload":       {}
}
```

| Campo | Tipo | Contenuto |
|---|---|---|
| `log_id` | UUID v4 | ID univoco — usato per idempotenza del Flush |
| `ts` | RFC3339 UTC | Timestamp operazione |
| `postazione` | string | Valore header `X-Postazione`, default `"sconosciuto"` |
| `action` | `UPDATE` \| `DELETE` | `UPDATE` per tutti gli upsert; `DELETE` per le cancellazioni |
| `resource_type` | `release` \| `artist` \| `label` \| `inventory` | Entità modificata |
| `resource_id` | string | ID del record |
| `payload` | JSON object | Snapshot **dopo** per UPDATE; snapshot **prima** per DELETE |

**File:** `$AUDIT_LOG_DIR/audit-YYYY-MM-DD.log` — rotazione giornaliera automatica all'apertura del file.

---

## Tabella DB — archivio storico

La tabella `audit_log` riceve le entry al momento del backup (flush prima di pg_dump). Fa parte dello schema `gestionale_db`.

```sql
CREATE TABLE audit_log (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    log_id        UUID        NOT NULL UNIQUE,
    ts            TIMESTAMPTZ NOT NULL,
    postazione    TEXT        NOT NULL,
    action        TEXT        NOT NULL,
    resource_type TEXT        NOT NULL,
    resource_id   TEXT        NOT NULL,
    payload       JSONB       NOT NULL
);

CREATE INDEX ON audit_log(ts);
CREATE INDEX ON audit_log(resource_type, resource_id);
```

---

## Package `internal/audit`

```
server/internal/audit/
├── audit.go       — Auditor, Entry, Log()
├── archiver.go    — Flush() e Clear()
└── audit_test.go  — test unitari con filesystem mockato
```

### `Auditor`

```go
type Auditor struct {
    logDir string
    pool   *pgxpool.Pool
    mu     sync.Mutex
}

func New(logDir string, pool *pgxpool.Pool) *Auditor

// Log scrive una entry nel file JSONL del giorno corrente.
// Legge la postazione dal context (iniettata dal middleware).
// Genera automaticamente log_id (UUID v4) e ts.
// Thread-safe. Non blocca mai: se la scrittura fallisce, logga l'errore su stderr.
func (a *Auditor) Log(ctx context.Context, e Entry)

// Flush legge tutti i file JSONL in logDir e inserisce le entry
// nella tabella audit_log. Idempotente: usa INSERT ON CONFLICT DO NOTHING
// (chiave: ts + postazione + resource_type + resource_id).
func (a *Auditor) Flush(ctx context.Context) error

// Clear elimina tutti i file JSONL in logDir.
// Va chiamato solo dopo che Flush + pg_dump sono andati a buon fine.
func (a *Auditor) Clear(ctx context.Context) error
```

### Middleware `X-Postazione`

Un middleware HTTP aggiunto al router legge l'header `X-Postazione` e lo inietta nel context della request. Se l'header manca, usa `"sconosciuto"`. Non blocca mai la richiesta.

```go
func PostazioneMiddleware(next http.Handler) http.Handler
func PostazioneFromCtx(ctx context.Context) string
```

---

## Integrazione negli handler

L'`Auditor` viene costruito in `main.go` e passato a `api.NewRouter()` (stesso pattern del `LookupService`).

**CREATE / UPDATE (upsert):** il payload è già nel body della request.

```go
func handleUpsertRelease(w http.ResponseWriter, r *http.Request) {
    var rc db.ReleaseCompleto
    if err := readJSON(r, &rc); err != nil { ... }
    if err := db.UpsertReleaseCompleto(r.Context(), rc); err != nil { ... }

    auditor.Log(r.Context(), audit.Entry{
        Action:       audit.UPDATE,
        ResourceType: "release",
        ResourceID:   strconv.FormatInt(rc.ReleaseID, 10),
        Payload:      rc,
    })
    w.WriteHeader(http.StatusNoContent)
}
```

**DELETE:** fetch prima, poi cancella, poi logga.

```go
func handleDeleteRelease(w http.ResponseWriter, r *http.Request) {
    id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)

    rc, err := db.GetReleaseCompleto(r.Context(), id)
    if err != nil { writeError(w, 404, err.Error()); return }

    if err := db.DeleteRelease(r.Context(), id); err != nil {
        writeError(w, 500, err.Error()); return
    }

    auditor.Log(r.Context(), audit.Entry{
        Action:       audit.DELETE,
        ResourceType: "release",
        ResourceID:   strconv.FormatInt(id, 10),
        Payload:      rc,
    })
    w.WriteHeader(http.StatusNoContent)
}
```

**Handler da aggiornare:** 17 totali
- 4 releases (list è GET, skip) → 3 write: upsert + delete + (upsert già copre create)
- 4 artists → upsert + delete
- 4 labels → upsert + delete
- 5 inventory → create + update + delete

---

## Scheduler backup

Goroutine avviata in `main.go`, due slot fissi: **13:00** e **19:00**.

### Ciclo per ogni slot

```
1. Verifica BACKUP_DIR accessibile
   ├── OK  → destDir = BACKUP_DIR
   └── KO  → destDir = BACKUP_DIR_FALLBACK
              notifica degraded (health endpoint + WS futuro)

2. auditor.Flush(ctx)
   └── KO  → logga errore, abort slot (file JSONL intatti)

3. pg_dump → destDir/backup-YYYYMMDD-HH.sql
   └── KO  → logga errore, abort slot (file JSONL intatti, audit_log popolata)

4. Se destDir == BACKUP_DIR_FALLBACK: skip Clear (dati non ancora su disco separato)
   Se destDir == BACKUP_DIR:
       auditor.Clear(ctx)
       scrivi BACKUP_DIR/last-backup.txt con timestamp

5. Se backup in fallback e ora BACKUP_DIR torna accessibile:
       sposta file da BACKUP_DIR_FALLBACK a BACKUP_DIR
       aggiorna last-backup.txt
```

### Startup — slot saltati

All'avvio, legge `last-backup.txt`. Se l'ultimo backup riuscito è prima dell'ultimo slot passato (13:00 o 19:00), esegue il ciclo immediatamente.

---

## Endpoint interni

Aggiunti al router sotto `/internal/`, accessibili solo da localhost (stessa policy di `/internal/discogs-updated`).

| Endpoint | Azione |
|---|---|
| `POST /internal/audit/archive` | Esegue Flush (file → DB) |
| `POST /internal/audit/clear` | Esegue Clear (elimina file JSONL) |

Utili per trigger manuali o script di emergenza.

---

## Health endpoint — stato backup

`GET /health` aggiunge:

```json
{
  "db": "ok",
  "backup_status": "ok" | "degraded" | "unknown",
  "last_backup":   "2026-04-29T13:00:00Z",
  "fallback_size": 0
}
```

`"degraded"` = ultimo slot ha usato il fallback. `"fallback_size"` = numero di file in `BACKUP_DIR_FALLBACK` ancora da spostare.

---

## Recovery — procedura

### Da disk failure del disco primario

1. Ripristina l'ultimo pg_dump da `BACKUP_DIR`
2. Applica i file JSONL rimanenti in `AUDIT_LOG_DIR` (quelli successivi al pg_dump)
3. Script di replay: legge ogni riga JSONL in ordine cronologico, esegue le operazioni corrispondenti tramite le API o direttamente via SQL

### Da corruzione logica

1. Identifica il timestamp dell'errore
2. Ripristina pg_dump precedente all'errore
3. Replay selettivo dei file JSONL fino al timestamp desiderato

---

## Testing

- **`audit_test.go`**: scrive entry su filesystem temporaneo, verifica formato JSONL, verifica rotazione file giornaliera
- **`archiver_test.go`**: mock del pool DB, verifica Flush (idempotente) e Clear
- **`scheduler_test.go`**: verifica logica slot saltati con clock mockato
- **Handler tests**: verifica che ogni handler write chiami `auditor.Log` con i campi corretti

---

## File e variabili di configurazione — riepilogo

```
.env
├── AUDIT_LOG_DIR        path disco separato per i JSONL
├── BACKUP_DIR           path disco separato per i pg_dump
├── BACKUP_DIR_FALLBACK  path locale emergenza
├── PG_DUMP_BIN          (default: pg_dump)
└── PG_DUMP_CONN         DSN per pg_dump (default: uguale a DB_URL)
```
