# DiscotecV3 — Gestionale Inventario Musicale

Applicazione desktop per la gestione professionale di inventari di dischi. Terza evoluzione del progetto, riscritta da zero con architettura client-server distribuita su LAN.

> 📚 Documentazione completa: [`docs/README.md`](docs/README.md) — API, configurazione, database, setup, operatività (backup e ripristino), stato del progetto e problemi noti.

---

## Architettura

```mermaid
graph TD
    %% Configurazione per non allargare troppo
    %%{init: {'flowchart': {'useMaxWidth': false}}}%%

    subgraph PC2["UFFICIO"]
        A["client1<br/>Wails + Svelte"]
    end

    subgraph PC1["CASSA"]
        direction TB
        B["client2<br/>Wails + Svelte"]
        C["Server<br/>Go (No Framework)"]
        E["discogs-import<br/>Daemon per la ricerca Discogs"]

        subgraph GRUPPO1["DATABASE"]
            direction LR
            D["DBSM<br/>Postgres"]
            F["DB_Discotec"]
            G["DB_Discogs"]
        end
    end

    %% I collegamenti devono avere i due trattini -- e la punta >
    A --> C
    B --> C
    C --> D
    C --> E
    D --> F
    D --> G
    E --> G
```

Il server spawna il daemon `discogs-import` come sottoprocesso con backoff automatico e SIGTERM on shutdown.

---

## Stack tecnologico

| Componente    | Tecnologia                                                                                     |
| ------------- | ---------------------------------------------------------------------------------------------- |
| Server        | Go 1.25, stdlib `net/http` (pattern Go 1.22+), nessun framework                                |
| DB driver     | `pgx/v5` + `pgxpool`, nessun ORM                                                               |
| Config        | `godotenv` + file `.env`                                                                       |
| Client        | Wails v2 + Svelte 3 + TypeScript + Vite                                                        |
| Deploy target | Windows 10                                                                                     |
| Database      | Un istanza PostgreSQL 15+ con due db locali: `discotec_db` gestionale, `discogs_db` per import |
| Discogs       | API REST v2 (fallback) + dump mensile locale (primario)                                        |

---

## Struttura repository

```text
DiscotecV3/
├── server/
│   ├── cmd/
│   │   ├── server/main.go          ← entry point HTTP + spawn discogs-import
│   │   └── discogs-import/         ← daemon import mensile dump Discogs
│   │       ├── main.go             ← loop giornaliero + checkpoint
│   │       ├── downloader.go       ← HEAD check S3 + download GZ streaming
│   │       ├── importer.go         ← pipeline XML → upsert PostgreSQL
│   │       ├── checkpoint.go       ← checkpoint.json read/write/archive
│   │       ├── notifier.go         ← HTTP notify verso il server
│   │       └── schema-postgres.sql ← schema discogs_db
│   └── internal/
│       ├── api/                    ← handlers REST
│       │   ├── router.go
│       │   ├── releases.go / artists.go / labels.go / inventory.go
│       │   ├── search.go           ← /search con fallback a 3 livelli
│       │   ├── health.go
│       │   └── internal.go         ← /internal/discogs-updated, /internal/audit/*
│       ├── audit/                  ← audit log JSONL, archiviazione, scheduler backup
│       ├── db/                     ← due pool (gestionale + discogs), modelli, repository
│       ├── discogs/                ← client API Discogs
│       ├── services/               ← LookupService (ricerca a 3 livelli)
│       └── ws/                     ← WebSocket hub
├── client/                         ← Wails app (frontend Svelte)
├── shared/                         ← tipi condivisi Go (vuoto)
├── docs/                           ← documentazione (indice in docs/README.md)
└── go.work                         ← workspace Go multi-modulo
```

---

## strategia di fallback

Le interazioni con i database sfruttano un fallback a più livelli:

- le quary cercano prima su il database principale `Discotec_DB`;
- se non porta risultato viene fatta la ricerca su `Discogs_offline_DB`;
- come ultima prova viene effettuata la ricerca su API Discogs;

## API Server

| Endpoint | Descrizione |
| --- | --- |
| `GET /health` | Health check DB + stato backup |
| `GET/POST /releases`, `GET/DELETE /releases/{id}` | Catalogo (release complete) |
| `GET/POST /artists`, `GET/DELETE /artists/{id}` | Artisti |
| `GET/POST /labels`, `GET/DELETE /labels/{id}` | Etichette |
| `GET/POST /inventory`, `GET/PUT/DELETE /inventory/{id}` | Inventario (`Mappa_Inventario`) |
| `GET /search?barcode=…` / `?q=…` | Ricerca con fallback a 3 livelli |
| `GET /ws?token=…&since=…` | WebSocket notifiche server → client |
| `POST /internal/discogs-updated` | Notifica da discogs-import (solo localhost) |
| `POST /internal/audit/archive`, `/internal/audit/clear` | Gestione manuale audit (solo localhost) |

Dettagli, parametri ed esempi: [`docs/api.md`](docs/api.md).

---

## Variabili d'ambiente (`.env`)

```bash
DB_URL=postgres://...              # gestionale_db (obbligatoria)
DISCOGS_DB_URL=postgres://...      # discogs_db
DISCOGS_TOKEN=...                  # token API Discogs
WS_TOKEN=...                       # segreto WebSocket condiviso con i client
AUDIT_LOG_DIR=...                  # file JSONL audit (disco separato)
BACKUP_DIR=...                     # pg_dump (disco separato)
PG_DUMP_CONN=postgres://...        # DSN per pg_dump (se vuota usa DB_URL)
IMPORT_DATA_DIR=/path/to/data      # directory dump Discogs
SERVER_INTERNAL_URL=http://localhost:8080
```

Elenco completo con default: [`docs/configurazione.md`](docs/configurazione.md). Template: [`server/.env.example`](server/.env.example).

---

## Avvio

```bash
# Server
cd server && go run ./cmd/server

# Test con backup automatico prima (PowerShell; richiede DB_TEST_URL, vedi docs/setup-sviluppo.md)
cd server && .\scripts\test-con-backup.ps1

# Client
cd client && wails dev
```

Guida completa: [`docs/setup-sviluppo.md`](docs/setup-sviluppo.md).

---

## Stato implementazione

Fatti: schema e layer DB, API REST, ricerca a 3 livelli, client API Discogs, WebSocket hub, audit log, scheduler backup, daemon `discogs-import`, scheletro del client con topbar.

Da fare (principali): vendite, collegamento del client al server (oggi le schermate usano dati finti), carico magazzino, EAN interno, migrazione da V2.

Dettaglio, problemi noti e decisioni aperte: [`docs/stato-e-lacune.md`](docs/stato-e-lacune.md).

---

## Strategia Discogs

Ricerca ibrida con priorità al DB locale:

1. query su `discotec_db`
2. Query su `discogs_db` (dump mensile, zero rate limit)
3. Fallback su API Discogs (rate limit 60 req/min) se non trovato in locale

Il daemon `discogs-import` scarica il dump mensile da S3, lo processa con pipeline parallela (N parser → writer), e notifica il server al completamento.
