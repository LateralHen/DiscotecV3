# DiscotecV3 — Gestionale Inventario Musicale

Applicazione desktop per la gestione professionale di inventari di dischi. Terza evoluzione del progetto, riscritta da zero con architettura client-server distribuita su LAN.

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
│       │   ├── albums.go / artists.go / labels.go / inventory.go
│       │   ├── health.go
│       │   └── internal.go         ← /internal/discogs-updated
│       └── db/                     ← pool, models, repository
├── client/                         ← Wails app (frontend Svelte)
├── shared/                         ← tipi condivisi Go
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
| `GET /health` | Health check |
| `GET/POST /albums` | Gestione album |
| `GET/POST /artists` | Gestione artisti |
| `GET/POST /labels` | Gestione etichette |
| `GET/POST /inventory` | Gestione inventario |
| `POST /internal/discogs-updated` | Notifica da discogs-import (download_started, import_completed, import_failed) |

---

## Variabili d'ambiente (`.env`)

```bash
DISCOTEC_DB_URL=postgres://...              # gestionale_db
DISCOGS_DB_URL=postgres://...      # discogs_db (read-only)
DISCOGS_KEY=...                    # API key Discogs
IMPORT_DATA_DIR=/path/to/data      # directory dump Discogs
SERVER_INTERNAL_URL=http://localhost:8080
```

---

## Avvio

```bash
# Server
cd server && go run ./cmd/server

# Test integrazione (richiede DB)
cd server && go test ./internal/db/ -v
```

---

## Stato implementazione

### Completato

- Schema PostgreSQL `discotec_db` — Album, Artisti, Etichette, Inventario
- DB layer — pool pgx/v5, modelli Go, repository CRUD completo
- API REST — tutti gli endpoint + `/internal/discogs-updated`
- Test di integrazione su DB reale
- `cmd/discogs-import` — daemon completo: download streaming, pipeline XML, upsert con savepoints, checkpoint, notifiche HTTP, graceful shutdown

### Da fare

- `internal/services/` — logica business: lookup Discogs (locale → API fallback), audit log
- `internal/ws/` — WebSocket hub per notifiche real-time ai client
- Audit log doppio: file 90gg + tabella DB
- Job di archiviazione automatica (14:00 e 19:00)
- Client Wails — interfaccia Svelte (scaffolding presente, UI da sviluppare)

---

## Strategia Discogs

Ricerca ibrida con priorità al DB locale:

1. query su `discotec_db`
2. Query su `discogs_db` (dump mensile, zero rate limit)
3. Fallback su API Discogs (rate limit 60 req/min) se non trovato in locale

Il daemon `discogs-import` scarica il dump mensile da S3, lo processa con pipeline parallela (N parser → writer), e notifica il server al completamento.
