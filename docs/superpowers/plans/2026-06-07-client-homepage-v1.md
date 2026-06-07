# Client Wails — Homepage v1 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implementare il client desktop Wails con homepage funzionante: topbar con navigazione, indicatore stato WebSocket live, nome postazione da `config.json`.

**Architecture:** Go (Wails v2) espone `GetConfig()` a Svelte via bindings auto-generati. Svelte gestisce la navigazione con uno store locale e lo stato WebSocket con uno store reattivo. La comunicazione con il server (REST + WS) avviene direttamente da Svelte — il layer Go nel client fa solo una cosa: leggere `config.json` dal disco.

**Tech Stack:** Wails v2.9, Svelte 4, TypeScript 5, Vite 5, Go 1.21+

---

## File map

```
client/
├── main.go                        ← NEW — entry point Wails
├── app.go                         ← NEW — Config struct + GetConfig()
├── app_test.go                    ← NEW — unit test readConfig
├── wails.json                     ← NEW — config progetto Wails
├── config.json                    ← NEW — config dev locale (non committare)
├── go.mod                         ← MODIFY — aggiungi dipendenza Wails
└── frontend/
    ├── index.html                 ← NEW
    ├── package.json               ← NEW
    ├── tsconfig.json              ← NEW
    ├── vite.config.ts             ← NEW
    └── src/
        ├── main.ts                ← NEW — mount Svelte
        ├── app.css                ← NEW — CSS variables + reset globale
        ├── App.svelte             ← NEW — topbar con dropdown + main area vuota
        └── lib/
            └── connection.ts      ← NEW — WebSocket store con auto-reconnect
```

**Nota design:** Nessuna Home.svelte per v1. Il main body è vuoto di default, esattamente come v2. I pannelli (Vendita, Ricerca, ecc.) vengono aggiunti nelle sessioni successive e appaiono inline nel body.

---

## Task 1: Wails CLI + dipendenza Go

**Files:**
- Modify: `client/go.mod`

- [ ] **Step 1: Installa il CLI Wails** (se non già presente)

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@latest
wails version   # verifica: deve stampare v2.x.x
```

- [ ] **Step 2: Aggiungi la dipendenza Wails a go.mod**

```bash
cd client
GOWORK=off go get github.com/wailsapp/wails/v2@latest
GOWORK=off go mod tidy
```

Expected: nessun errore; `go.sum` viene aggiornato.

- [ ] **Step 3: Verifica build vuota**

```bash
cd client
GOWORK=off go build ./...   # nessun file Go ancora → OK se esce senza errori
```

---

## Task 2: Layer Go — app.go e main.go

**Files:**
- Create: `client/app.go`
- Create: `client/app_test.go`
- Create: `client/main.go`

- [ ] **Step 1: Scrivi il test per readConfig prima dell'implementazione**

Crea `client/app_test.go`:

```go
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadConfigFromFile(t *testing.T) {
	dir := t.TempDir()
	data := map[string]string{
		"station":    "Cassa",
		"server_url": "http://192.168.1.10:8080",
		"ws_token":   "segreto",
	}
	b, _ := json.Marshal(data)
	os.WriteFile(filepath.Join(dir, "config.json"), b, 0644)

	cfg := readConfigFrom(filepath.Join(dir, "config.json"))

	if !cfg.Valid {
		t.Fatal("expected Valid=true")
	}
	if cfg.Station != "Cassa" {
		t.Errorf("Station: got %q, want %q", cfg.Station, "Cassa")
	}
	if cfg.ServerURL != "http://192.168.1.10:8080" {
		t.Errorf("ServerURL: got %q", cfg.ServerURL)
	}
}

func TestReadConfigMissingFile(t *testing.T) {
	cfg := readConfigFrom("/nonexistent/config.json")
	if cfg.Valid {
		t.Fatal("expected Valid=false for missing file")
	}
	if cfg.Station != "Dev" {
		t.Errorf("expected Dev fallback, got %q", cfg.Station)
	}
}
```

- [ ] **Step 2: Esegui il test — deve fallire (funzione non esiste)**

```bash
cd client && GOWORK=off go test ./... 2>&1 | head -5
```

Expected: errore di compilazione "undefined: readConfigFrom".

- [ ] **Step 3: Implementa app.go**

Crea `client/app.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
)

// configFile rispecchia il JSON su disco (snake_case).
type configFile struct {
	Station   string `json:"station"`
	ServerURL string `json:"server_url"`
	WSToken   string `json:"ws_token"`
}

// Config è la struct esposta a Svelte via Wails bindings.
// Senza json tag: Wails usa i nomi dei campi Go (PascalCase) in TypeScript.
type Config struct {
	Station   string
	ServerURL string
	WSToken   string
	Valid     bool
}

type App struct {
	ctx    context.Context
	config Config
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	exe, err := os.Executable()
	if err != nil {
		a.config = devConfig()
		return
	}
	a.config = readConfigFrom(filepath.Join(filepath.Dir(exe), "config.json"))
}

func (a *App) GetConfig() Config {
	return a.config
}

func readConfigFrom(path string) Config {
	data, err := os.ReadFile(path)
	if err != nil {
		return devConfig()
	}
	var f configFile
	if err := json.Unmarshal(data, &f); err != nil || f.Station == "" {
		return devConfig()
	}
	return Config{
		Station:   f.Station,
		ServerURL: f.ServerURL,
		WSToken:   f.WSToken,
		Valid:     true,
	}
}

func devConfig() Config {
	return Config{Station: "Dev", ServerURL: "http://localhost:8080", Valid: false}
}
```

- [ ] **Step 4: Esegui il test — deve passare**

```bash
cd client && GOWORK=off go test ./... -v 2>&1 | tail -10
```

Expected:
```
--- PASS: TestReadConfigFromFile (0.00s)
--- PASS: TestReadConfigMissingFile (0.00s)
PASS
```

- [ ] **Step 5: Crea main.go**

```go
package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()
	err := wails.Run(&options.App{
		Title:  "DiscotecV3",
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 13, G: 13, B: 15, A: 255},
		OnStartup:        app.startup,
		Bind:             []interface{}{app},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
```

- [ ] **Step 6: Verifica build Go** (il frontend non esiste ancora → l'embed fallirà, OK)

```bash
cd client && GOWORK=off go vet ./...
```

Expected: warning sull'embed mancante, ma nessun errore di tipo.

- [ ] **Step 7: Commit**

```bash
cd client
git add app.go app_test.go main.go go.mod go.sum
git commit -m "feat(client): add Wails entry point and GetConfig binding"
```

---

## Task 3: Wails config + config dev locale

**Files:**
- Create: `client/wails.json`
- Create: `client/config.json`

- [ ] **Step 1: Crea wails.json**

```json
{
  "$schema": "https://wails.io/schemas/config.v2.json",
  "name": "DiscotecV3",
  "outputfilename": "DiscotecV3",
  "frontend:install": "npm install",
  "frontend:build": "npm run build",
  "frontend:dev:watcher": "npm run dev",
  "frontend:dev:serverUrl": "auto",
  "author": {
    "name": "Emiliano Moriconi",
    "email": "e.moriconi01@gmail.com"
  }
}
```

- [ ] **Step 2: Crea config.json (per sviluppo locale)**

```json
{
  "station": "Dev",
  "server_url": "http://localhost:8080",
  "ws_token": ""
}
```

> **Nota:** In `wails dev`, l'eseguibile temporaneo viene creato in una directory di build. `readConfigFrom` non troverà questo config.json e userà il fallback `devConfig()`. Va bene per sviluppo. Per testare il config reale, costruisci con `wails build` e affianca `config.json` all'eseguibile.

- [ ] **Step 3: Assicurati che config.json sia in .gitignore**

Controlla `client/.gitignore` o il `.gitignore` radice — `config.json` non deve essere committato (contiene il ws_token della postazione reale). Se non c'è già:

```bash
echo "client/config.json" >> /home/emiliano/Documents/Personale/NEGOZIO/DiscotecV3/.gitignore
```

- [ ] **Step 4: Commit**

```bash
git add client/wails.json .gitignore
git commit -m "feat(client): add Wails project config"
```

---

## Task 4: Frontend scaffolding

**Files:**
- Create: `client/frontend/package.json`
- Create: `client/frontend/tsconfig.json`
- Create: `client/frontend/vite.config.ts`
- Create: `client/frontend/index.html`
- Create: `client/frontend/src/main.ts`
- Create: `client/frontend/src/app.css`

- [ ] **Step 1: Crea package.json**

```json
{
  "private": true,
  "scripts": {
    "dev": "vite",
    "build": "vite build",
    "preview": "vite preview"
  },
  "devDependencies": {
    "@sveltejs/vite-plugin-svelte": "^3.0.0",
    "svelte": "^4.2.0",
    "typescript": "^5.3.0",
    "vite": "^5.0.0"
  }
}
```

- [ ] **Step 2: Crea tsconfig.json**

```json
{
  "compilerOptions": {
    "target": "ESNext",
    "useDefineForClassFields": true,
    "module": "ESNext",
    "moduleResolution": "bundler",
    "strict": true,
    "noEmit": true,
    "paths": {
      "$wails/*": ["./wailsjs/*"]
    }
  },
  "include": ["src/**/*.ts", "src/**/*.svelte"],
  "exclude": ["node_modules"]
}
```

- [ ] **Step 3: Crea vite.config.ts**

```ts
import { defineConfig } from 'vite'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import path from 'path'

export default defineConfig({
  plugins: [svelte()],
  resolve: {
    alias: {
      '$wails': path.resolve(__dirname, 'wailsjs'),
    },
  },
  build: {
    outDir: 'dist',
  },
})
```

- [ ] **Step 4: Crea index.html**

```html
<!DOCTYPE html>
<html lang="it">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
    <title>DiscotecV3</title>
  </head>
  <body>
    <div id="app"></div>
    <script type="module" src="/src/main.ts"></script>
  </body>
</html>
```

- [ ] **Step 5: Crea src/main.ts**

```ts
import './app.css'
import App from './App.svelte'

const app = new App({ target: document.getElementById('app')! })

export default app
```

- [ ] **Step 6: Crea src/app.css**

```css
*, *::before, *::after { box-sizing: border-box; margin: 0; padding: 0; }

:root {
  --bg:          #0d0d0f;
  --surface:     #17171c;
  --surface2:    #1e1e26;
  --border:      #2a2a35;
  --accent:      #7c3aed;
  --accent-hi:   #a855f7;
  --text:        #e8e8f0;
  --muted:       #6b6b80;
  --green:       #22c55e;
  --red:         #ef4444;
}

html, body {
  height: 100%;
  background: var(--bg);
  color: var(--text);
  font-family: 'Segoe UI', system-ui, sans-serif;
  user-select: none;
  -webkit-user-select: none;
}

#app {
  height: 100vh;
}
```

- [ ] **Step 7: Installa dipendenze npm**

```bash
cd client/frontend && npm install
```

Expected: `node_modules/` creata, nessun errore.

- [ ] **Step 8: Commit**

```bash
cd /home/emiliano/Documents/Personale/NEGOZIO/DiscotecV3
git add client/frontend/package.json client/frontend/tsconfig.json client/frontend/vite.config.ts client/frontend/index.html client/frontend/src/main.ts client/frontend/src/app.css
git commit -m "feat(client): add frontend scaffolding (Vite + Svelte + TS)"
```

---

## Task 5: WebSocket store

**Files:**
- Create: `client/frontend/src/lib/connection.ts`

Lo store espone `connected` (boolean reattivo) e `connectWS(serverUrl, token)`. La connessione si riconnette automaticamente ogni 5 secondi se cade. Si gestisce da `App.svelte` all'avvio.

- [ ] **Step 1: Crea src/lib/connection.ts**

```ts
import { writable } from 'svelte/store'

export const connected = writable(false)

let ws: WebSocket | null = null
let timer: ReturnType<typeof setTimeout> | null = null

export function connectWS(serverUrl: string, token: string): void {
  const wsUrl = serverUrl.replace(/^http/, 'ws') + '/ws?token=' + encodeURIComponent(token)

  function open() {
    if (ws) ws.close()
    ws = new WebSocket(wsUrl)

    ws.onopen = () => {
      connected.set(true)
      if (timer) { clearTimeout(timer); timer = null }
    }

    ws.onclose = () => {
      connected.set(false)
      timer = setTimeout(open, 5000)
    }

    ws.onerror = () => {
      ws?.close()
    }
  }

  open()
}
```

> **Come funziona lo store Svelte:** `writable(false)` crea un valore reattivo. In qualsiasi componente Svelte puoi scrivere `$connected` e il componente si aggiorna automaticamente quando il valore cambia — senza bisogno di event listener manuali.

- [ ] **Step 2: Commit**

```bash
git add client/frontend/src/lib/connection.ts
git commit -m "feat(client): add WebSocket connection store with auto-reconnect"
```

---

## Task 6: App.svelte con menu dropdown

**Files:**
- Create: `client/frontend/src/App.svelte`

**Layout:**
```
┌──────────────────────────────────────────────────────────────────┐ 40px
│ DiscotecV3 │ Vendita ▾  Ricerca ▾  Magazzino ▾  Modifica ▾      │ ● Connesso │ Cassa
├──────────────────────────────────────────────────────────────────┤
│                                                                  │
│   (vuoto — i pannelli appariranno qui nelle sessioni future)     │
│                                                                  │
└──────────────────────────────────────────────────────────────────┘
```

**Pattern dropdown:** click sul menu item apre il dropdown; click altrove chiude. Stessa UX di v2. L'`action` selezionata viene salvata in una variabile — per ora non renderizza nulla (pannelli da implementare).

> **Come funzionano i Wails bindings:** quando esegui `wails dev`, Wails genera automaticamente `frontend/wailsjs/go/main/App.js` e il tipo `App.d.ts`. L'import `'$wails/go/main/App'` funziona grazie all'alias in vite.config.ts. La funzione `GetConfig()` è asincrona perché la chiamata attraversa il bridge Go↔JS.

- [ ] **Step 1: Crea src/App.svelte**

```svelte
<script lang="ts">
  import { onMount } from 'svelte'
  import { connected, connectWS } from './lib/connection'

  type Action =
    | 'vendita:barcode'
    | 'ricerca:globale' | 'ricerca:marca' | 'ricerca:autore'
    | 'ricerca:esecutore' | 'ricerca:titolo' | 'ricerca:genere'
    | 'magazzino:carico'
    | 'modifica:scheda'

  const MENU: { id: string; label: string; items: { action: Action; label: string }[] }[] = [
    {
      id: 'vendita', label: 'Vendita',
      items: [
        { action: 'vendita:barcode', label: 'Per codice a barre' },
      ],
    },
    {
      id: 'ricerca', label: 'Ricerca',
      items: [
        { action: 'ricerca:globale',    label: 'Globale'     },
        { action: 'ricerca:marca',      label: 'Marca'       },
        { action: 'ricerca:autore',     label: 'Autore'      },
        { action: 'ricerca:esecutore',  label: 'Esecutore'   },
        { action: 'ricerca:titolo',     label: 'Titolo'      },
        { action: 'ricerca:genere',     label: 'Genere'      },
      ],
    },
    {
      id: 'magazzino', label: 'Magazzino',
      items: [
        { action: 'magazzino:carico', label: 'Carico merce' },
      ],
    },
    {
      id: 'modifica', label: 'Modifica',
      items: [
        { action: 'modifica:scheda', label: 'Scheda articolo' },
      ],
    },
  ]

  let openMenu: string | null = null
  let currentAction: Action | null = null
  let station = '…'

  function toggleMenu(id: string) {
    openMenu = openMenu === id ? null : id
  }

  function selectAction(action: Action) {
    currentAction = action
    openMenu = null
  }

  onMount(async () => {
    try {
      const { GetConfig } = await import('$wails/go/main/App')
      const cfg = await GetConfig()
      station = cfg.Station ?? 'Dev'
      if (cfg.WSToken) connectWS(cfg.ServerURL, cfg.WSToken)
    } catch {
      station = 'Dev'
    }
  })
</script>

<svelte:window on:click={() => { openMenu = null }} />

<div class="app">
  <header class="topbar">
    <span class="logo">DiscotecV3</span>

    <nav class="nav">
      {#each MENU as menu}
        <div class="menu-item" class:open={openMenu === menu.id}>
          <button
            class="menu-trigger"
            on:click|stopPropagation={() => toggleMenu(menu.id)}
          >
            {menu.label} <span class="arrow">▾</span>
          </button>
          {#if openMenu === menu.id}
            <div class="dropdown">
              {#each menu.items as item}
                <button
                  class="dropdown-item"
                  on:click={() => selectAction(item.action)}
                >
                  {item.label}
                </button>
              {/each}
            </div>
          {/if}
        </div>
      {/each}
    </nav>

    <div class="status" class:online={$connected} class:offline={!$connected}>
      <span class="dot"></span>
      <span class="status-text">{$connected ? 'Connesso' : 'Non raggiungibile'}</span>
      <span class="sep">|</span>
      <span class="station-name">{station}</span>
    </div>
  </header>

  <div class="body">
    <!-- currentAction: {currentAction ?? 'nessuna'} — pannelli da implementare -->
  </div>
</div>

<style>
  .app {
    height: 100vh;
    display: grid;
    grid-template-rows: 40px 1fr;
  }

  /* ── Topbar ── */
  .topbar {
    display: flex;
    align-items: stretch;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
    position: relative;
    z-index: 100;
  }

  .logo {
    display: flex;
    align-items: center;
    padding: 0 16px;
    font-size: 12px;
    font-weight: 700;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--accent-hi);
    border-right: 1px solid var(--border);
    white-space: nowrap;
  }

  /* ── Nav ── */
  .nav {
    display: flex;
    align-items: stretch;
    flex: 1;
  }

  .menu-item {
    position: relative;
  }

  .menu-trigger {
    display: flex;
    align-items: center;
    gap: 5px;
    padding: 0 16px;
    height: 100%;
    font-size: 13px;
    font-weight: 500;
    color: var(--muted);
    background: transparent;
    border: none;
    cursor: pointer;
    transition: color 0.15s, background 0.15s;
    white-space: nowrap;
  }

  .menu-trigger:hover,
  .menu-item.open .menu-trigger {
    color: var(--text);
    background: var(--surface2);
  }

  .arrow {
    font-size: 9px;
    opacity: 0.5;
    transition: transform 0.15s;
  }
  .menu-item.open .arrow {
    transform: rotate(180deg);
    opacity: 1;
  }

  /* ── Dropdown ── */
  .dropdown {
    position: absolute;
    top: 100%;
    left: 0;
    min-width: 180px;
    background: var(--surface2);
    border: 1px solid var(--border);
    border-top: none;
    border-radius: 0 0 6px 6px;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.5);
    overflow: hidden;
  }

  .dropdown-item {
    display: block;
    width: 100%;
    padding: 9px 16px;
    font-size: 13px;
    text-align: left;
    color: var(--muted);
    background: transparent;
    border: none;
    cursor: pointer;
    transition: background 0.12s, color 0.12s;
  }

  .dropdown-item:hover {
    background: rgba(124, 58, 237, 0.12);
    color: var(--text);
  }

  /* ── Status ── */
  .status {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 0 16px;
    font-size: 12px;
    margin-left: auto;
    border-left: 1px solid var(--border);
  }

  .dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    flex-shrink: 0;
    transition: background 0.3s, box-shadow 0.3s;
  }

  .online .dot  { background: var(--green); box-shadow: 0 0 5px var(--green); }
  .offline .dot { background: var(--red);   box-shadow: 0 0 5px var(--red);   }

  .status-text { transition: color 0.3s; }
  .online  .status-text { color: var(--green); }
  .offline .status-text { color: var(--red);   }

  .sep          { color: var(--border); }
  .station-name { color: var(--muted);  }

  /* ── Body ── */
  .body {
    overflow: hidden;
  }
</style>
```

- [ ] **Step 2: Verifica manuale dropdown**

Dopo `wails dev`:
- [ ] Click su "Vendita" → dropdown mostra "Per codice a barre"
- [ ] Click su "Ricerca" → dropdown mostra 6 voci (Globale, Marca, Autore, Esecutore, Titolo, Genere)
- [ ] Click fuori dal menu → dropdown si chiude
- [ ] Due menu aperti contemporaneamente non possono esistere

- [ ] **Step 3: Commit**

```bash
git add client/frontend/src/App.svelte
git commit -m "feat(client): implement menubar with dropdowns — v2 UX pattern, dark theme"
```

---

## Task 7: Smoke test — prima esecuzione

- [ ] **Step 1: Avvia l'app in modalità dev**

```bash
cd client && wails dev
```

`wails dev` fa automaticamente:
1. Genera i bindings TypeScript in `frontend/wailsjs/`
2. Avvia il server Vite
3. Apre la finestra dell'app

Expected: finestra desktop 1280×800 con topbar scura, nome postazione "Dev" al centro, pallino rosso (nessun server attivo).

- [ ] **Step 2: Verifica comportamento base**

Checklist manuale:
- [ ] La topbar mostra "DiscotecV3" a sinistra con accent viola
- [ ] I 4 menu (Vendita, Ricerca, Magazzino, Modifica) con freccia ▾ sono visibili
- [ ] Il pallino a destra è rosso con "Non raggiungibile" (nessun server attivo)
- [ ] A destra del pallino compare "Dev" come nome postazione
- [ ] Clic su "Ricerca" → dropdown mostra 6 voci
- [ ] Clic su una voce → dropdown si chiude, body rimane vuoto (corretto)
- [ ] Clic fuori → dropdown si chiude
- [ ] Hot reload: modifica il colore `--accent-hi` in app.css → la finestra si aggiorna senza riavviare

- [ ] **Step 3: (Opzionale) Verifica con server attivo**

Se il server Go è in esecuzione e hai un ws_token in config.json vicino all'eseguibile di build:

```bash
cd client && wails build
# affianca config.json all'eseguibile generato in build/bin/
cp config.json build/bin/
./build/bin/DiscotecV3
```

Expected: pallino verde con "Connesso".

- [ ] **Step 4: Commit finale**

```bash
git add client/frontend/package-lock.json
git commit -m "chore(client): add npm lockfile"
```

---

## Note post-implementazione

**Wails bindings:** dopo il primo `wails dev`, controlla `client/frontend/wailsjs/go/main/App.d.ts` per vedere i nomi esatti dei campi TypeScript. Se differiscono da `Station`, `ServerURL`, `WSToken`, aggiorna `App.svelte` di conseguenza.

**Prossimi step (sessioni future):**
- `Vendita.svelte` — barcode → fetch → mostra prodotto
- `Ricerca.svelte` — ricerca testuale → tabella → dettaglio
- `Magazzino.svelte` — barcode → fallback 3 livelli → carico
- `Modifica.svelte` — edit scheda prodotto
- Schermata di errore bloccante se `config.Valid === false` in produzione
