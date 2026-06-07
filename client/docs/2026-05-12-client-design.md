# Design: Client Wails — DiscotecV3

> Scope v1: Homepage. I flussi (Vendita, Ricerca, Magazzino, Modifica) vengono aggiunti in sessioni successive.

---

## 1. Architettura generale

Il client è un'applicazione desktop Windows (`.exe`) costruita con **Wails v2**.

Wails combina due parti:

- **Go** — crea la finestra nativa, legge file dal disco, confeziona tutto in un `.exe`
- **Svelte + TypeScript** — la UI che l'operatore vede, gira dentro la finestra come una pagina web

Le due parti si parlano: Svelte può chiamare funzioni Go esposte via Wails bindings.

**La comunicazione con il server** avviene direttamente da Svelte via `fetch` HTTP e WebSocket. Il Go nel client non fa da proxy: chiama il server solo per cose che richiedono accesso al filesystem locale.

---

## 2. Struttura del progetto

```bash 
client/
├── main.go              ← avvia Wails, carica config.json, crea finestra
├── app.go               ← struct App: espone GetConfig() a Svelte
├── config.json          ← configurazione locale della postazione
├── wails.json           ← metadati app (nome, dimensioni finestra, icona)
├── go.mod
├── go.sum
├── docs/                ← documentazione del client (questo file)
└── frontend/
    ├── src/
    │   ├── App.svelte           ← componente root: gestisce la navigazione tra schermate
    │   ├── lib/
    │   │   ├── api.ts           ← tutte le chiamate fetch al server REST
    │   │   └── connection.ts    ← store WebSocket: stato connessione (connected/disconnected)
    │   └── screens/
    │       └── Home.svelte      ← schermata homepage
    ├── index.html
    ├── vite.config.ts
    ├── tsconfig.json
    └── package.json
```

---

## 3. Configurazione locale (`config.json`)

Ogni postazione ha un `config.json` nella directory dell'eseguibile, impostato al momento dell'installazione:

```json
{
  "station": "Cassa",
  "server_url": "http://192.168.1.10:8080",
  "ws_token": "segreto-condiviso"
}
```

| Campo | Descrizione |
| --- | --- |
| `station` | Nome della postazione — usato nell'audit log e mostrato in UI |
| `server_url` | URL base del server Go (REST + WebSocket) |
| `ws_token` | Token di autenticazione WebSocket (deve corrispondere a `WS_TOKEN` nel `.env` del server) |

Se `config.json` è assente o malformato, l'app mostra una schermata di errore bloccante che indica all'operatore di contattare chi gestisce il sistema.

---

## 4. Layer Go nel client (`app.go`)

Il Go nel client ha una responsabilità sola: leggere `config.json` e restituirlo a Svelte.

```go
type Config struct {
    Station   string `json:"station"`
    ServerURL string `json:"server_url"`
}

func (a *App) GetConfig() Config {
    // legge config.json dalla directory dell'eseguibile
    // se non esiste, restituisce valori di default sicuri
}
```

Svelte chiama `GetConfig()` una volta all'avvio. Da quel momento, `server_url` viene usato per costruire tutti gli URL delle chiamate REST e WebSocket.

---

## 5. Navigazione tra schermate

Non si usa una libreria di routing. La navigazione è gestita da uno **store Svelte** in `App.svelte`:

```text
currentScreen: "home" | "vendita" | "ricerca" | "magazzino" | "modifica"
```

`App.svelte` mostra il componente corrispondente al valore corrente dello store. I bottoni della homepage aggiornano lo store, il che fa apparire la schermata giusta.

Analogia Go: è come uno `switch` su un `enum` che decide quale handler usare.

---

## 6. Connessione WebSocket

All'avvio, `connection.ts` apre una connessione WebSocket verso `ws://{server_url}/ws?token={ws_token}` (il server legge il token come query param, come implementato in `internal/ws/handler.go`).

Lo store `connected: boolean` è reattivo: tutti i componenti che lo leggono si aggiornano automaticamente quando lo stato cambia.

La homepage usa questo store per mostrare l'indicatore di stato (verde = connesso, rosso = disconnesso).

In futuro, gli eventi che arrivano via WS (es. un altro client ha aggiornato l'inventario) verranno ricevuti qui e propagati agli store delle schermate interessate.

---

## 7. Homepage (`Home.svelte`)

**Contenuto:**

- 4 bottoni grandi: **Vendita**, **Ricerca**, **Magazzino**, **Modifica**
- Indicatore stato server: pallino verde/rosso + testo ("Connesso" / "Server non raggiungibile")
- Nome postazione (es. "Cassa") — letto da `config.json`

**Comportamento:**

- Clic su un bottone → aggiorna `currentScreen` in `App.svelte` → appare la schermata corrispondente
- Lo stato della connessione è live: se il server va giù mentre si è in homepage, il pallino diventa rosso senza ricaricare la pagina

---

## 8. Flussi futuri (fuori scope v1)

I componenti seguenti verranno aggiunti in sessioni successive, uno alla volta:

| Schermata | File | Flusso |
| --- | --- | --- |
| `Vendita.svelte` | `screens/Vendita.svelte` | Barcode → fetch → mostra prodotto |
| `Ricerca.svelte` | `screens/Ricerca.svelte` | Testo → lista risultati → dettaglio |
| `Magazzino.svelte` | `screens/Magazzino.svelte` | Barcode → ricerca 3 livelli → carico |
| `Modifica.svelte` | `screens/Modifica.svelte` | Seleziona prodotto → edit → salva |

Il barcode scanner (HID USB, emula tastiera + Enter) non richiede driver speciali: ogni schermata che lo usa tiene un campo input focalizzato e ascolta l'evento `Enter`.
