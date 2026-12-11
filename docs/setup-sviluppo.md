# Ambiente di sviluppo

Guida per preparare una macchina di sviluppo, avviare i componenti e lanciare i test. Ultimo allineamento al codice: 2026-12-04.

---

## 1. Prerequisiti

| Strumento | Versione | Note |
| --- | --- | --- |
| Go | **1.25.9** (da `go.work` e dai `go.mod`) | |
| PostgreSQL | 15+ | Con `psql` e `pg_dump` nel `PATH` |
| Node.js + npm | LTS recente | Per il frontend Svelte del client |
| Wails CLI | v2 (il client usa `wails/v2 v2.12.0`) | `go install github.com/wailsapp/wails/v2/cmd/wails@latest`, poi `wails doctor` |
| WebView2 | — | Su Windows 10/11 è già presente o installato da Wails |
| Python 3 | opzionale | Solo per gli script storici / migrazione V2 |

---

## 2. Struttura del workspace Go

`go.work` alla radice unisce tre moduli:

| Modulo | Path | Contenuto |
| --- | --- | --- |
| `discotec/server` | `server/` | Server HTTP + daemon `discogs-import` |
| `discotec/client` | `client/` | App desktop Wails |
| `discotec/shared` | `shared/` | Vuoto per ora (solo `go.mod`), pensato per i tipi condivisi |

Dentro `client/` alcuni comandi Wails vanno lanciati con `GOWORK=off` (vedi il piano `docs/superpowers/plans/2026-06-07-client-homepage-v1.md`).

---

## 3. Database locale

Seguire [database.md § Creazione da zero](database.md#3-creazione-da-zero). Per lo sviluppo conviene un terzo DB usa-e-getta per i test:

```sql
CREATE DATABASE gestionale_test OWNER discotec;
```

e applicargli `server/internal/db/schema_postgres.sql`.

---

## 4. Server

```bash
cd server
cp .env.example .env      # poi compilare (vedi docs/configurazione.md)
go run ./cmd/server
```

Il server:

1. apre `gestionale_db` (obbligatorio) e `discogs_db` (opzionale);
2. avvia HTTP su `SERVER_ADDR`;
3. lancia `discogs-import` come sottoprocesso (riavvio con backoff 1m → 5m → 15m);
4. avvia lo scheduler backup se `BACKUP_DIR` è impostata.

Verifica rapida:

```bash
curl http://localhost:8080/health
curl "http://localhost:8080/search?q=abbey"
```

**Durante lo sviluppo, per non far partire l'importer** (che scarica decine di GB), puntare `DISCOGS_IMPORT_BIN` a un percorso inesistente: il server logga "avvio fallito" e riprova periodicamente senza conseguenze.

### Compilare i binari

```bash
cd server
go build -o bin/server.exe ./cmd/server
go build -o bin/discogs-import.exe ./cmd/discogs-import
```

Tenere i due `.exe` nella **stessa cartella**: il server cerca `discogs-import` accanto al proprio eseguibile. Su Windows, se il binario si chiama `discogs-import.exe`, conviene impostare `DISCOGS_IMPORT_BIN` col percorso completo (la ricerca automatica cerca il nome senza estensione).

### Importer da solo

```bash
cd server
go run ./cmd/discogs-import
```

Controlla subito il dump del mese corrente, poi ogni 24 ore. Riprende da `checkpoint.json` se interrotto.

---

## 5. Client

```bash
cd client
cp config.example.json config.json   # usato solo dal binario compilato
cd frontend && npm install && cd ..
wails dev                             # hot reload
wails build                           # produce build/bin/DiscotecV3.exe
```

Dopo `wails build`, copiare `config.json` accanto a `build/bin/DiscotecV3.exe`.

Note:

- I binding Go → TypeScript vengono generati in `frontend/wailsjs/` (ignorata da git) e importati tramite l'alias `$wails` definito in `vite.config.ts`.
- In `wails dev` il `config.json` non viene trovato (il binario è temporaneo) e il client usa `ServerURL = http://localhost:8080` senza token: l'indicatore WS resta rosso finché non si imposta un token.
- Oggi le schermate **Vendita** e **Ricerca** lavorano su dati finti (`MOCK`) e non chiamano il server.

---

## 6. Test

```bash
cd server
go test ./internal/audit/ ./internal/ws/ ./internal/services/   # unit, nessun DB
DB_TEST_URL=postgres://discotec:PASSWORD@localhost:5432/gestionale_test go test ./internal/db/ ./internal/api/ -v
cd ../client && go test ./...
```

| Package | Tipo | Requisiti |
| --- | --- | --- |
| `internal/audit` | unit (filesystem temporaneo) | — |
| `internal/ws` | unit (`httptest`) | — |
| `internal/services` | unit con mock | — |
| `internal/db` | integrazione | DB con schema applicato. `TestConnection` usa **solo** `DB_URL` e fallisce se manca |
| `internal/api` | integrazione | Saltati se non c'è un DB |
| `client` | unit (`readConfigFrom`) | — |

> ⚠️ **Pericolo dati.** I test in `internal/db/repo_test.go` fanno `TRUNCATE ... CASCADE` su tutte le tabelle del gestionale a fine test; quelli in `internal/api/audit_handler_test.go` scrivono record di prova (es. release 42 "Test") senza ripulirli. Entrambi usano `DB_TEST_URL` e, **se non è impostata, ricadono su `DB_URL`**, che nel `.env` punta al gestionale vero. Sulla macchina della cassa non lanciare mai `go test ./...` senza `DB_TEST_URL` verso un DB di test.

---

## 7. Convenzioni

- Niente framework HTTP né ORM: stdlib `net/http` + `pgx/v5` con SQL scritto a mano.
- Lingua: commenti, log e messaggi di errore in italiano; nomi Go in inglese o italiano secondo il dominio (`VoceInventario`, `UpsertArtist`).
- Log con prefisso tra parentesi per sottosistema: `[main]`, `[db:gestionale]`, `[audit]`, `[backup]`, `[ws]`, `[importer]`, `[lookup]`.
- Design e piani nuovi vanno in `docs/superpowers/specs/` e `docs/superpowers/plans/` con prefisso data `AAAA-MM-GG-`.
- `CLAUDE.md` è in `.gitignore`: le istruzioni per l'assistente restano locali.
