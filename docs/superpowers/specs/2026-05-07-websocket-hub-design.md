# WebSocket Hub — Design Document

**Data:** 2026-05-07
**Scope:** `server/internal/ws/`, integrazione in `main.go`, `api/router.go`, `api/internal.go`

---

## Obiettivo

Notificare in tempo reale i client Wails degli eventi server-side (import Discogs, stato backup, ecc.). Comunicazione unidirezionale: solo server → client.

---

## Libreria

`nhooyr.io/websocket` — integrazione nativa con `net/http` e context Go, gestione automatica di ping/pong e chiusure. Aggiunta come dipendenza esplicita in `go.mod`.

---

## Struttura file

```
server/internal/ws/
├── event.go    — tipo Event (seq, type, ts, data)
├── hub.go      — Hub: mutex, mappa connessioni, ring buffer, Broadcast()
└── handler.go  — HTTP handler: auth, upgrade WS, replay, write loop
```

---

## Formato evento

```json
{
  "seq":  42,
  "type": "discogs_updated",
  "ts":   "2026-05-07T14:32:00Z",
  "data": { "event": "completed", "dump_date": "2026-05" }
}
```

| Campo  | Tipo             | Contenuto |
|--------|------------------|-----------|
| `seq`  | uint64           | Numero sequenziale monotono, assegnato dal hub al momento del `Broadcast` |
| `type` | string           | Identificatore dell'evento (es. `"discogs_updated"`, `"backup_degraded"`) |
| `ts`   | RFC3339 UTC      | Timestamp del momento in cui l'evento è stato generato |
| `data` | json.RawMessage  | Payload specifico del tipo di evento; ogni emitter definisce la propria struttura |

**Tipi di evento previsti:**

| `type`              | Emitter                         | `data` |
|---------------------|---------------------------------|--------|
| `discogs_updated`   | `handleDiscogsUpdated`          | `{ "event": "...", "dump_date": "...", "message": "..." }` |
| `backup_degraded`   | scheduler backup (futuro)       | `{ "slot": "14:00" }` |
| `backup_ok`         | scheduler backup (futuro)       | `{ "slot": "19:00", "dest": "primary" }` |

---

## Ring buffer

- Array circolare di capacità fissa: **100 eventi** (slot di `[]byte` già JSON-encodati)
- Ogni `Broadcast` incrementa il contatore `seq` e sovrascrive il più vecchio quando il buffer è pieno
- Protetto dallo stesso mutex del hub
- Perso al riavvio del server (comportamento voluto)

---

## Autenticazione

- Query param `?token=<valore>` verificato **prima** dell'upgrade WS
- Il valore atteso viene da `WS_TOKEN` in `.env`
- Se mancante o errato → `401 Unauthorized` (risposta HTTP normale, connessione chiusa)
- Se `WS_TOKEN` non è impostato in `.env` → il server logga un warning all'avvio e rifiuta tutte le connessioni WS

---

## Endpoint

```
GET /ws?token=<WS_TOKEN>&since=<seq>
```

| Parametro | Obbligatorio | Comportamento se assente |
|-----------|-------------|--------------------------|
| `token`   | sì          | `401 Unauthorized`       |
| `since`   | no          | replay di tutto il buffer (equivale a `since=0`) |

---

## Ciclo di vita connessione

1. Handler legge `token` → `401` se errato
2. Handler legge `since` (default 0)
3. Upgrade WS con `nhooyr.io/websocket`
4. `hub.subscribe(conn, since)` — registra la connessione, ritorna slice degli eventi con `seq > since`
5. Handler invia gli eventi di replay in sequenza sulla connessione
6. Loop principale: `conn.Read()` in loop — i client non inviano nulla, ma la lettura rileva la disconnessione
7. Alla disconnessione (errore lettura o context cancellato): `hub.unsubscribe(conn)`

**Rimozione client falliti:** `Broadcast` acquisisce il mutex, copia gli eventi nel ring buffer, poi itera sulle connessioni scrivendo **fuori dal mutex** (per evitare deadlock tra la scrittura WS bloccante e `unsubscribe` che richiede lo stesso lock). Le connessioni su cui la scrittura fallisce vengono raccolte in una slice temporanea e rimosse con una seconda acquisizione del mutex al termine del loop.

---

## Hub — interfaccia Go

```go
package ws

type Hub struct {
    mu      sync.Mutex
    conns   map[*websocket.Conn]struct{}
    ring    [ringSize][]byte
    head    int    // prossima posizione di scrittura
    count   int    // eventi presenti nel buffer
    nextSeq uint64 // prossimo seq da assegnare
}

const ringSize = 100

func New() *Hub

// Broadcast assegna seq, JSON-encoda l'evento, lo aggiunge al ring buffer
// e lo invia a tutte le connessioni registrate.
// Se la scrittura su una connessione fallisce, quella connessione viene rimossa.
func (h *Hub) Broadcast(evType string, data any)

func (h *Hub) subscribe(conn *websocket.Conn, since uint64) [][]byte
func (h *Hub) unsubscribe(conn *websocket.Conn)
```

---

## Handler — firma

```go
// Handler ritorna un http.HandlerFunc che gestisce l'upgrade WS.
func Handler(hub *Hub, token string) http.HandlerFunc
```

---

## Integrazione

### `main.go`

```go
wsToken := os.Getenv("WS_TOKEN")
if wsToken == "" {
    log.Println("[ws] WS_TOKEN non impostato: connessioni WS rifiutate")
}
hub := ws.New()

srv := &http.Server{
    Handler: api.NewRouter(lookupSvc, hub, wsToken),
    ...
}
```

### `api/router.go`

```go
func NewRouter(svc *services.LookupService, hub *ws.Hub, wsToken string) *http.ServeMux {
    ...
    mux.HandleFunc("GET /ws", ws.Handler(hub, wsToken))
    ...
}
```

### `api/internal.go`

```go
// handleDiscogsUpdated diventa una closure che riceve il hub
func handleDiscogsUpdated(hub *ws.Hub) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        ...
        hub.Broadcast("discogs_updated", ev)
        w.WriteHeader(http.StatusOK)
    }
}
```

### `.env`

```
WS_TOKEN=<segreto-condiviso>
```

---

## Testing

- **`hub_test.go`** (unit, nessun DB):
  - `Broadcast` aggiunge al ring buffer con seq crescente
  - ring buffer circolare: al 101° evento sovrascrive il primo
  - `subscribe(since=0)` ritorna tutti gli eventi nel buffer
  - `subscribe(since=N)` ritorna solo quelli con `seq > N`
  - client disconnesso viene rimosso automaticamente al prossimo `Broadcast`

- **`handler_test.go`** (unit con `httptest`):
  - token errato → 401
  - token corretto → upgrade WS riuscito
  - replay degli eventi bufferizzati al connect

---

## Variabili `.env` aggiuntive

```
WS_TOKEN=<segreto-condiviso>
```
