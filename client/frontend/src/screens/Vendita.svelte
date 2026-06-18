<script lang="ts">
  import { createEventDispatcher, onMount } from 'svelte'

  export let serverUrl: string = ''  // usato in futuro per fetch reali

  const dispatch = createEventDispatcher()

  type Prodotto = {
    marca: string
    sigla: string
    titolo: string
    esistenza: number
    prezzo: number
  }

  let barcodeEl: HTMLInputElement
  let clienteEl: HTMLInputElement
  let barcode = ''
  let quantita = 1
  let cliente = ''
  let prodotto: Prodotto | null = null
  let errore = ''
  let messaggio = ''

  onMount(() => barcodeEl.focus())

  // Mock: simula ricerca per barcode
  const MOCK: Record<string, Prodotto> = {
    '1111111111006': { marca: 'EFSA',       sigla: '006',     titolo: 'SINF N 39 K 543, N 40 K 550', esistenza: 1, prezzo: 8.00  },
    '1234567890123': { marca: 'SANTANTIMO', sigla: 'SAN-01',  titolo: 'OPERA OMNIA VOL.1',           esistenza: 3, prezzo: 14.90 },
    '0000000000001': { marca: 'FONIT',      sigla: 'LPX 001', titolo: 'MUSICA CLASSICA',             esistenza: 0, prezzo: 5.00  },
  }

  function cerca(e: KeyboardEvent) {
    if (e.key !== 'Enter' || !barcode.trim()) return
    errore = ''
    messaggio = ''

    // TODO: sostituire con fetch(`${serverUrl}/search?barcode=${barcode}`)
    const risultato = MOCK[barcode.trim()]
    if (risultato) {
      prodotto = risultato
      quantita = 1
      cliente = ''
    } else {
      prodotto = null
      errore = 'Articolo non trovato'
    }
  }

  function conferma() {
    if (!prodotto) return
    // TODO: POST ${serverUrl}/vendita
    messaggio = `Venduta: ${quantita}× ${prodotto.marca} ${prodotto.sigla}`
    reset()
  }

  function reset() {
    barcode = ''
    prodotto = null
    quantita = 1
    cliente = ''
    errore = ''
    barcodeEl.focus()
  }

  function esci() {
    dispatch('close')
  }

  // Barra spaziatrice = Conferma, tranne nel campo Cliente (dove lo spazio serve a scrivere)
  function onSpazioConferma(e: KeyboardEvent) {
    if (e.key !== ' ' || !prodotto || e.target === clienteEl) return
    e.preventDefault()
    conferma()
  }
</script>

<svelte:window on:keydown={onSpazioConferma} />

<div class="panel">
  <div class="panel-header">
    <span>Vendita per codice a barre</span>
  </div>

  <div class="panel-body">
    {#if messaggio}
      <div class="messaggio">{messaggio}</div>
    {/if}

    <div class="row">
      <label>Codice</label>
      <input
        bind:this={barcodeEl}
        bind:value={barcode}
        on:keydown={cerca}
        class="input-code"
        placeholder="Scansiona o digita…"
        autocomplete="off"
        spellcheck="false"
      />
    </div>

    <div class="row">
      <label>Marca</label>
      <input value={prodotto?.marca ?? ''} readonly tabindex="-1" />
    </div>

    <div class="row">
      <label>Sigla</label>
      <input value={prodotto?.sigla ?? ''} readonly tabindex="-1" />
    </div>

    <div class="row">
      <label>Titolo</label>
      <input value={prodotto?.titolo ?? ''} readonly tabindex="-1" class="input-wide" />
    </div>

    <div class="row">
      <label>Quantità</label>
      <input
        type="number"
        bind:value={quantita}
        min="1"
        max={prodotto?.esistenza ?? 1}
        class="input-small"
        disabled={!prodotto}
      />
      <span class="esistenza-label">
        Esistenza:
        <strong class:zero={prodotto?.esistenza === 0}>
          {prodotto?.esistenza ?? '—'}
        </strong>
      </span>
    </div>

    <div class="row">
      <label>Prezzo</label>
      <input value={prodotto ? prodotto.prezzo.toFixed(2) + ' €' : ''} readonly tabindex="-1" class="input-small" />
    </div>

    <div class="row">
      <label>Cliente</label>
      <input bind:this={clienteEl} bind:value={cliente} disabled={!prodotto} placeholder="opzionale" />
    </div>

    {#if errore}
      <div class="errore">{errore}</div>
    {/if}

    <div class="actions">
      <button class="btn-conferma" disabled={!prodotto} on:click={conferma}>
        Conferma
      </button>
      <button class="btn-esci" on:click={esci}>
        Esci
      </button>
    </div>
  </div>
</div>

<style>
  .panel {
    margin: 24px;
    width: 420px;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
    box-shadow: 0 4px 20px rgba(0, 0, 0, 0.12);
  }

  .panel-header {
    background: var(--accent);
    color: #fff;
    font-size: var(--fs);
    font-weight: 600;
    padding: 8px 14px;
    letter-spacing: 0.03em;
  }

  .panel-body {
    background: var(--surface);
    padding: 16px 14px;
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  /* ── Righe form ── */
  .row {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  label {
    width: 70px;
    flex-shrink: 0;
    font-size: var(--fs-sm);
    color: var(--muted);
    text-align: right;
  }

  input {
    flex: 1;
    background: var(--surface2);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 5px 8px;
    font-size: var(--fs);
    color: var(--text);
    outline: none;
    font-family: inherit;
  }

  input:focus {
    border-color: var(--accent);
    box-shadow: 0 0 0 2px rgba(124, 58, 237, 0.2);
  }

  input[readonly], input:disabled {
    color: var(--muted);
    cursor: default;
  }

  input.input-code {
    font-family: 'Courier New', monospace;
    letter-spacing: 0.05em;
  }

  input.input-small { flex: 0 0 80px; }
  input.input-wide  { flex: 1; }

  /* ── Esistenza ── */
  .esistenza-label {
    font-size: var(--fs-sm);
    color: var(--muted);
    white-space: nowrap;
  }
  .esistenza-label strong      { color: var(--text); }
  .esistenza-label strong.zero { color: var(--red); }

  /* ── Messaggi ── */
  .errore {
    font-size: var(--fs-sm);
    color: var(--red);
    padding: 4px 0;
  }

  .messaggio {
    font-size: var(--fs-sm);
    color: var(--green);
    padding: 4px 0;
  }

  /* ── Bottoni ── */
  .actions {
    display: flex;
    gap: 10px;
    margin-top: 6px;
  }

  button {
    padding: 6px 20px;
    font-size: var(--fs);
    border-radius: 4px;
    cursor: pointer;
    border: 1px solid var(--border);
    font-family: inherit;
    transition: background 0.15s, color 0.15s;
  }

  .btn-conferma {
    background: var(--accent);
    color: #fff;
    border-color: var(--accent);
  }
  .btn-conferma:hover:not(:disabled) { background: var(--accent-hi); border-color: var(--accent-hi); }
  .btn-conferma:disabled { opacity: 0.4; cursor: default; }

  .btn-esci {
    background: transparent;
    color: var(--muted);
  }
  .btn-esci:hover { color: var(--text); background: var(--surface2); }
</style>
