# Audit Log — Implementation Notes

**Data:** 2026-05-12
**Scope:** server — `internal/audit`, handler updates, `main.go`, router

---

## Cosa è stato implementato

Implementazione completa del sistema audit log secondo lo spec `2026-04-29-audit-log-backup-design.md`.

---

## Package `internal/audit`

### `audit.go`

Tipi e interfacce pubbliche:

| Simbolo | Tipo | Descrizione |
|---|---|---|
| `Logger` | interface | `Log(ctx, Entry)` — usato dagli handler |
| `Archiver` | interface | `Flush(ctx)`, `Clear(ctx)` — usato dagli endpoint interni |
| `Service` | interface | `Logger + Archiver` — implementato da `*Auditor` |
| `Auditor` | struct | Implementazione concreta |
| `Entry` | struct | Dati da loggare (Action, ResourceType, ResourceID, Payload) |
| `Action` | type | `UPDATE` o `DELETE` |

Funzioni di contesto:

- `WithPostazione(ctx, string) context.Context` — inietta il nome postazione nel context
- `PostazioneFromCtx(ctx) string` — legge la postazione dal context (default: `"sconosciuto"`)
- `PostazioneMiddleware(next) http.Handler` — legge `X-Postazione` e chiama `WithPostazione`

`Log()` è thread-safe, non blocca mai: se la scrittura fallisce logga su stderr e prosegue. Il file è `$AUDIT_LOG_DIR/audit-YYYY-MM-DD.log`, rotazione automatica per data.

### `archiver.go`

- `Flush(ctx)` — legge tutti i file `audit-*.log` in `logDir` e fa `INSERT INTO audit_log ... ON CONFLICT (log_id) DO NOTHING`. Idempotente.
- `Clear(ctx)` — cancella solo i file `audit-*.log`, ignora tutto il resto (es. `last-backup.txt`).

### `scheduler.go`

- `RunScheduler(ctx, BackupConfig)` — goroutine con slot fissi 13:00 e 19:00 UTC. All'avvio esegue subito se ha saltato uno slot.
- `NextSlot(now) time.Time` — prossimo slot dopo `now`.
- `MissedSlots(backupDir, now) bool` — true se `last-backup.txt` è precedente all'ultimo slot passato (o il file non esiste).

**Ciclo backup:**
1. Verifica `BACKUP_DIR` accessibile (fallback su `BACKUP_DIR_FALLBACK`)
2. `Flush()` — se fallisce, abort (file JSONL intatti)
3. `pg_dump -f backup-YYYYMMDD-HH.sql` — se fallisce, abort
4. Se primary disk: `Clear()` + aggiorna `last-backup.txt`
5. Se backup era in fallback e primary torna disponibile: sposta i file

---

## Handler aggiornati

9 handler write convertiti da `http.HandlerFunc` a `func(audit.Logger) http.HandlerFunc`:

| File | Handler | Action |
|---|---|---|
| `releases.go` | `handleUpsertRelease` | UPDATE release |
| `releases.go` | `handleDeleteRelease` | DELETE release (fetch prima) |
| `artists.go` | `handleUpsertArtista` | UPDATE artist |
| `artists.go` | `handleDeleteArtista` | DELETE artist (fetch prima) |
| `labels.go` | `handleUpsertEtichetta` | UPDATE label |
| `labels.go` | `handleDeleteEtichetta` | DELETE label (fetch prima) |
| `inventory.go` | `handleCreateVoceInventario` | UPDATE inventory |
| `inventory.go` | `handleUpdateVoceInventario` | UPDATE inventory |
| `inventory.go` | `handleDeleteVoceInventario` | DELETE inventory (fetch prima) |

I DELETE fanno `GET` dal DB prima di cancellare, così il payload contiene lo snapshot pre-cancellazione.

---

## Modifiche a file esistenti

### `api/router.go`

- `NewRouter` ora accetta `audit.Service`, `backupDir`, `backupFallback`
- Applica `audit.PostazioneMiddleware` sull'intero mux
- Aggiunge `POST /internal/audit/archive` e `POST /internal/audit/clear`
- Restituisce `http.Handler` invece di `*http.ServeMux`

### `api/health.go`

`GET /health` ora include:

```json
{
  "db": { ... },
  "backup_status": "ok" | "degraded" | "unknown",
  "last_backup": "2026-05-12T13:00:00Z",
  "fallback_size": 0
}
```

`"degraded"` = ci sono file in `BACKUP_DIR_FALLBACK`. `"unknown"` = `BACKUP_DIR` non configurato.

### `cmd/server/main.go`

- Legge `AUDIT_LOG_DIR` (default `/tmp/discotec-audit`)
- Legge `BACKUP_DIR`, `BACKUP_DIR_FALLBACK`, `PG_DUMP_BIN`, `PG_DUMP_CONN`
- Crea `audit.New(auditLogDir, db.GestionalePool)`
- Passa l'auditor a `api.NewRouter`
- Avvia `audit.RunScheduler` come goroutine (solo se `BACKUP_DIR` è impostato)

---

## Variabili `.env` da aggiungere

```
AUDIT_LOG_DIR=/percorso/disco/separato/audit
BACKUP_DIR=/percorso/disco/separato/backup
BACKUP_DIR_FALLBACK=/var/discotec/backup-fallback
PG_DUMP_CONN=postgres://...   # default: uguale a DB_URL
PG_DUMP_BIN=pg_dump           # opzionale
```

---

## Schema DB — da applicare

La tabella `audit_log` in `gestionale_db` non è ancora stata creata. Query da eseguire:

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

## Test

| File | Test | Tipo |
|---|---|---|
| `audit/audit_test.go` | 6 test: JSONL format, postazione default, multi-riga, rotazione file, middleware | Unit (filesystem temp) |
| `audit/archiver_test.go` | 4 test: Clear, Clear su dir vuota, Clear ignora non-log, Flush senza DB | Unit (filesystem temp) |
| `audit/scheduler_test.go` | 7 test: NextSlot (4 casi), MissedSlots (3 casi) | Unit (puro) |
| `api/audit_handler_test.go` | 5 test: ogni handler write chiama Log con i campi corretti | Integrazione (skip senza DB) |
