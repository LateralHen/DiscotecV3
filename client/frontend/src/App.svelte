<script lang="ts">
  import { onMount } from 'svelte'
  import { connected, connectWS } from './lib/connection'
  import Vendita from './screens/Vendita.svelte'
  import Ricerca from './screens/Ricerca.svelte'

  type RicercaMode = 'barcode' | 'globale' | 'marca' | 'autore' | 'esecutore' | 'titolo' | 'genere'

  type Action =
    | 'vendita:barcode' | 'ricerca:barcode'
    | 'ricerca:globale' | 'ricerca:marca' | 'ricerca:autore'
    | 'ricerca:esecutore' | 'ricerca:titolo' | 'ricerca:genere'
    | 'magazzino:carico'
    | 'modifica:scheda'

  const MENU: { id: string; label: string; action?: Action; items?: { action?: Action; label: string }[] }[] = [
    {
      id: 'Articoli', label: 'Articoli', action: 'ricerca:barcode'
    },
    {
      id: 'ricerca', label: 'Ricerca',
      items: [
        { action: 'ricerca:globale',   label: 'Globale'    },
        { action: 'ricerca:marca',     label: 'Marca'      },
        { action: 'ricerca:autore',    label: 'Autore'     },
        { action: 'ricerca:esecutore', label: 'Esecutore'  },
        { action: 'ricerca:titolo',    label: 'Titolo'     },
        { action: 'ricerca:genere',    label: 'Genere'     },
      ],
    },
    {
      id: 'fornitori', label: 'Fornitori' ,
      items: [
        {label: 'Elenco'},
        {label: 'Stampa'},
      ]
    },
    {
      id: 'vendita', label: 'Vendita', action: 'vendita:barcode'
    },
    {
      id: 'Stampa', label: 'Stampa',
      items: [
        {label: 'Per titolo'},
        {label: 'Fornitori'},
        {label: 'Marca'},
        {label: 'Autore'},
        {label: 'Esecutore'},
        {label:'Venduti distribuzione'},
        {label:'Venduti'},
      ]
    },
    {
      id: 'servizio', label: 'Servizio',
    },

  ]

  let openMenu: string | null = null
  let currentAction: Action | null = null
  let station = '…'
  let serverUrl = ''

  $: ricercaMode = currentAction?.startsWith('ricerca:')
    ? (currentAction.split(':')[1] as RicercaMode)
    : null

  async function uscita() {
    try {
      const { Quit } = await import('$wails/runtime/runtime')
      Quit()
    } catch {
      window.close()
    }
  }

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
      serverUrl = cfg.ServerURL ?? ''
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
          
          {#if menu.items}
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
          {:else if menu.action}
            <button
              class="menu-trigger"
              on:click={() => { if (menu.action) selectAction(menu.action) }}
            >
              {menu.label}
            </button>
          {/if}

        </div>
      {/each}
      <button class="menu-trigger uscita" on:click={uscita}>
        Uscita
      </button>
    </nav>

    <div class="status" class:online={$connected} class:offline={!$connected}>
      <span class="dot"></span>
      <span class="status-text">{$connected ? 'Connesso' : 'Non raggiungibile'}</span>
      <span class="sep">|</span>
      <span class="station-name">{station}</span>
    </div>
  </header>

  <div class="body">
    {#if currentAction === 'vendita:barcode'}
      <Vendita {serverUrl} on:close={() => { currentAction = null }} />
    {:else if ricercaMode}
      {#key currentAction}
        <Ricerca mode={ricercaMode} {serverUrl} on:close={() => { currentAction = null }} />
      {/key}
    {/if}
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
    font-size: var(--fs);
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
    font-size: var(--fs);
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

  .uscita:hover {
    color: var(--red) !important;
    background: rgba(239, 68, 68, 0.08) !important;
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
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.15);
    overflow: hidden;
  }

  .dropdown-item {
    display: block;
    width: 100%;
    padding: 9px 16px;
    font-size: var(--fs);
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
    font-size: var(--fs);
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
    height: 100%;
  }
</style>
