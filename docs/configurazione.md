# Configurazione

> Fonte di verità: le chiamate `os.Getenv` in `server/` e `client/app.go`. Ultimo allineamento: 2026-12-04.
> Il `README.md` storico citava `DISCOTEC_DB_URL` e `DISCOGS_KEY`: **non sono letti dal codice Go**. I nomi corretti sono quelli qui sotto.

---

## 1. Server (`server/.env`)

Caricato con `godotenv` dalla **directory di lavoro** del processo. Il file è in `.gitignore`.

### Database

| Variabile | Obbligatoria | Default | Uso |
| --- | --- | --- | --- |
| `DB_URL` | **sì** | — | DSN di `gestionale_db`. Se manca il server termina |
| `DISCOGS_DB_URL` | no | — | DSN di `discogs_db`. Se manca il livello 2 della ricerca è disabilitato. Letta anche da `discogs-import` (lì è obbligatoria) |

### Rete e WebSocket

| Variabile | Obbligatoria | Default | Uso |
| --- | --- | --- | --- |
| `SERVER_ADDR` | no | `:8080` | Indirizzo di ascolto HTTP |
| `WS_TOKEN` | consigliata | — | Segreto condiviso per `/ws`. Deve coincidere con `ws_token` nel `config.json` dei client. Se vuota `/ws` rifiuta tutte le connessioni |

### Discogs

| Variabile | Obbligatoria | Default | Uso |
| --- | --- | --- | --- |
| `DISCOGS_TOKEN` | no | — | Personal access token Discogs (header `Authorization: Discogs token=...`). Se manca il livello 3 (API) è disabilitato |
| `DISCOGS_IMPORT_BIN` | no | `discogs-import.exe` (Windows) o `discogs-import` accanto all'eseguibile del server, altrimenti nel `PATH` | Percorso del daemon importer lanciato come sottoprocesso |

> `DISCOGS_KEY` è usata solo dallo script Python di prova `server/cmd/discogs-import/request.py`.

### Audit e backup

| Variabile | Obbligatoria | Default | Uso |
| --- | --- | --- | --- |
| `AUDIT_LOG_DIR` | consigliata | `/tmp/discotec-audit` | Cartella dei file JSONL `audit-YYYY-MM-DD.log`. Va messa sul **disco separato** |
| `BACKUP_DIR` | consigliata | — | Cartella dei `pg_dump` + `last-backup.txt` (disco separato). **Se vuota lo scheduler backup non parte** |
| `BACKUP_DIR_FALLBACK` | no | `/var/discotec/backup-fallback` | Usata se `BACKUP_DIR` non è scrivibile |
| `PG_DUMP_BIN` | no | `pg_dump` | Percorso di `pg_dump.exe` se non è nel `PATH` |
| `PG_DUMP_CONN` | no | `DB_URL` | DSN passato a `pg_dump`. Se vuota si usa `DB_URL`; se mancano entrambe il backup viene annullato |

### Test

| Variabile | Obbligatoria | Default | Uso |
| --- | --- | --- | --- |
| `DB_TEST_URL` | per i test su DB | — | DSN del database di test. Il nome deve contenere `test` e non può coincidere con `DB_URL`. Se manca i test su DB vengono saltati |
| `TEST_BACKUP_DIR` | no | `server\backups-pre-test` | Dove `scripts/test-con-backup.ps1` salva i dump prima dei test |
| `TEST_BACKUP_KEEP` | no | `10` | Quanti backup pre-test tenere |

> ⚠️ I default `/tmp/...` e `/var/...` sono percorsi Linux. Sul target Windows 10 impostare sempre percorsi espliciti (es. `D:\discotec\audit`).

### Esempio `.env` (Windows, cassa)

```ini
# Database
DB_URL=postgres://discotec:PASSWORD@localhost:5432/gestionale_db
DISCOGS_DB_URL=postgres://discotec:PASSWORD@localhost:5432/discogs_db

# Rete
SERVER_ADDR=:8080
WS_TOKEN=cambia-questo-segreto

# Discogs
DISCOGS_TOKEN=xxxxxxxxxxxxxxxx
# DISCOGS_IMPORT_BIN=C:\discotec\discogs-import.exe

# Audit / backup (D: = disco separato)
AUDIT_LOG_DIR=D:\discotec\audit
BACKUP_DIR=D:\discotec\backup
BACKUP_DIR_FALLBACK=C:\discotec\backup-fallback
PG_DUMP_BIN=C:\Program Files\PostgreSQL\16\bin\pg_dump.exe
PG_DUMP_CONN=postgres://discotec:PASSWORD@localhost:5432/gestionale_db

# discogs-import
IMPORT_DATA_DIR=D:\discotec\discogs-dumps
SERVER_INTERNAL_URL=http://localhost:8080
```

Un template senza segreti da tenere in repo è [`server/.env.example`](../server/.env.example).

---

## 2. Daemon `discogs-import`

Legge lo stesso `.env` (dalla propria directory di lavoro, che coincide con quella del server quando è lanciato come sottoprocesso).

| Variabile | Obbligatoria | Default | Uso |
| --- | --- | --- | --- |
| `DISCOGS_DB_URL` | **sì** | — | Destinazione dell'import |
| `IMPORT_DATA_DIR` | no | `./data/discogs-dumps` | Dove scaricare i `.xml.gz` e tenere `checkpoint.json`. Servono decine di GB liberi |
| `SERVER_INTERNAL_URL` | no | `http://localhost:8080` | Dove inviare le notifiche `/internal/discogs-updated` |

---

## 3. Client (`config.json`)

Un file per postazione, **accanto all'eseguibile** (`DiscotecV3.exe`). È in `.gitignore`.

```json
{
  "station": "Cassa",
  "server_url": "http://192.168.1.10:8080",
  "ws_token": "cambia-questo-segreto"
}
```

| Campo | Uso |
| --- | --- |
| `station` | Nome postazione mostrato in UI. Pensato per l'header `X-Postazione` dell'audit (oggi il client non lo invia ancora) |
| `server_url` | Base URL del server; il WS si ottiene sostituendo `http` con `ws` |
| `ws_token` | Deve essere uguale a `WS_TOKEN` del server. Se vuoto il client non apre il WS |

Comportamento se il file manca, non è JSON valido o `station` è vuoto: il client parte con la config di sviluppo (`Station: "Dev"`, `ServerURL: http://localhost:8080`, nessun token) e `Valid: false`. La schermata di errore bloccante descritta nel design **non è ancora implementata**: oggi `Valid` non viene controllato dalla UI.

Durante `wails dev` l'eseguibile è temporaneo: `config.json` viene cercato nella cartella del binario generato, quindi in sviluppo si usa di fatto la config di default.

---

## 4. Nomi dei database

Nei documenti compaiono tre nomi per lo stesso DB del gestionale: `gestionale_db`, `discotec_db`, `Discotec_DB`. Il codice non impone un nome (dipende dal DSN in `DB_URL`). Questa documentazione usa **`gestionale_db`**.
