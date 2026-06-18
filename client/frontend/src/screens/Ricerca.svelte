<script lang="ts">
  import { createEventDispatcher, onMount } from 'svelte'
  import type { Articolo } from '../lib/types'
  import Prodotti from './Prodotti.svelte'
  import DettProd from './DettProd.svelte'

  export let mode: 'barcode' | 'globale' | 'marca' | 'autore' | 'esecutore' | 'titolo' | 'genere' = 'globale'
  export let serverUrl: string = ''

  const dispatch = createEventDispatcher()

  const MOCK: Articolo[] = [
    { codice: '1111111111006', marca: 'EFSA',        sigla: '006',     autore: 'MOZART',    esecutore: 'BOUR ERNEST+SWF BADEN BADEN SO', titolo: 'SINF N 39 K 543, N 40 K 550', distribuzione: 'USATO',   collocazione: 'M', genere: 'CLA', tipo: 'CD', quantita: 1, esistenza: 0, prezzo: 8.00,  prezzoListino: 1.00,  iva: 22, scorta: 0, dataDisco: '', dataUscita: '' },
    { codice: '1111111111015', marca: 'EFSA',        sigla: '015',     autore: 'BEETHOVEN', esecutore: 'KARAJAN',                        titolo: 'SINFONIA N.5',                distribuzione: 'USATO',   collocazione: 'M', genere: 'CLA', tipo: 'CD', quantita: 1, esistenza: 1, prezzo: 8.00,  prezzoListino: 1.00,  iva: 22, scorta: 0, dataDisco: '', dataUscita: '' },
    { codice: '1111111111019', marca: 'HUNGAROTON',  sigla: 'CDC1019', autore: 'LISZT',     esecutore: 'RICHTER',                        titolo: 'SONATA IN SI MINORE',         distribuzione: 'NORMALE', collocazione: 'H', genere: 'CLA', tipo: 'CD', quantita: 1, esistenza: 0, prezzo: 5.00,  prezzoListino: 5.00,  iva: 22, scorta: 0, dataDisco: '', dataUscita: '' },
    { codice: '1234567891011', marca: 'SANTANTIMO',  sigla: '01',      autore: 'VARI',      esecutore: 'SANTANTIMO',                     titolo: 'RACCOLTA VOL.1',              distribuzione: 'NORMALE', collocazione: 'S', genere: 'LEG', tipo: 'CD', quantita: 1, esistenza: 1, prezzo: 14.90, prezzoListino: 12.00, iva: 22, scorta: 1, dataDisco: '', dataUscita: '' },
    { codice: '1234567891012', marca: 'SANTANTIMO',  sigla: '02',      autore: 'VARI',      esecutore: 'SANTANTIMO',                     titolo: 'RACCOLTA VOL.2',              distribuzione: 'NORMALE', collocazione: 'S', genere: 'LEG', tipo: 'CD', quantita: 1, esistenza: 1, prezzo: 14.90, prezzoListino: 12.00, iva: 22, scorta: 1, dataDisco: '', dataUscita: '' },
    { codice: '0013491100227', marca: 'DELOS',       sigla: '1002',    autore: 'PROKOFIEV', esecutore: 'SAN FRANCISCO SO',               titolo: 'SINFONIA N.5',                distribuzione: 'NORMALE', collocazione: 'D', genere: 'CLA', tipo: 'CD', quantita: 1, esistenza: 0, prezzo: 7.00,  prezzoListino: 7.00,  iva: 22, scorta: 0, dataDisco: '', dataUscita: '' },
    { codice: '0013491101224', marca: 'DELOS',       sigla: '1012',    autore: 'BRAHMS',    esecutore: 'JAMES DEPREIST',                 titolo: 'SINFONIE 1 & 2',              distribuzione: 'NORMALE', collocazione: 'D', genere: 'CLA', tipo: 'CD', quantita: 1, esistenza: 0, prezzo: 19.70, prezzoListino: 15.00, iva: 22, scorta: 0, dataDisco: '', dataUscita: '' },
  ]

  type View = 'form' | 'results' | 'detail'
  let view: View = 'form'
  let results: Articolo[] = []
  let selected: Articolo | null = null

  let fCodice = '', fMarca = '', fSigla = '', fAutore = '', fEsecutore = '', fTitolo = '', fGenere = '', fDistribuzione = ''
  let firstInput: HTMLInputElement

  $: title = {
    barcode: 'Ricerca per Codice a Barre', globale: 'Ricerca Globale', marca: 'Ricerca per Marca', autore: 'Ricerca per Autore',
    esecutore: 'Ricerca per Esecutore', titolo: 'Ricerca per Titolo', genere: 'Ricerca per Genere',
  }[mode]

  onMount(() => firstInput?.focus())

  function cerca() {
    const match = (val: string, q: string) => val.toLowerCase().includes(q.toLowerCase().trim())
    let res = [...MOCK]
    if (mode === 'globale') {
      if (fMarca)         res = res.filter(a => match(a.marca, fMarca))
      if (fSigla)         res = res.filter(a => match(a.sigla, fSigla))
      if (fAutore)        res = res.filter(a => match(a.autore, fAutore))
      if (fEsecutore)     res = res.filter(a => match(a.esecutore, fEsecutore))
      if (fTitolo)        res = res.filter(a => match(a.titolo, fTitolo))
      if (fGenere)        res = res.filter(a => match(a.genere, fGenere))
      if (fDistribuzione) res = res.filter(a => match(a.distribuzione, fDistribuzione))
    } else if (mode === 'barcode')   { res = fCodice.trim()    ? res.filter(a => a.codice === fCodice.trim())     : [] }
    else if (mode === 'marca')       { res = fMarca.trim()     ? res.filter(a => match(a.marca,      fMarca))     : [] }
    else if (mode === 'autore')      { res = fAutore.trim()    ? res.filter(a => match(a.autore,     fAutore))    : [] }
    else if (mode === 'esecutore')   { res = fEsecutore.trim() ? res.filter(a => match(a.esecutore,  fEsecutore)) : [] }
    else if (mode === 'titolo')      { res = fTitolo.trim()    ? res.filter(a => match(a.titolo,     fTitolo))    : [] }
    else if (mode === 'genere')      { res = fGenere.trim()    ? res.filter(a => match(a.genere,     fGenere))    : [] }
    results = res
    view = 'results'
  }

  function keydown(e: KeyboardEvent) { if (e.key === 'Enter') cerca() }
  function apriDettaglio(a: Articolo) { selected = a; view = 'detail' }
  function tornaRisultati() { view = 'results'; selected = null }
  function nuovaRicerca() { view = 'form' }
  function esci() { dispatch('close') }
</script>

<!-- ── FORM VIEW ── -->
{#if view === 'form'}
  <div class="panel" class:wide={mode === 'globale'}>
    <div class="panel-header">{title}</div>
    <div class="panel-body">

      {#if mode === 'barcode'}
        <div class="field">
          <label>Codice a barre</label>
          <input bind:this={firstInput} bind:value={fCodice} on:keydown={keydown} class="input-code" placeholder="Scansiona o digita…" autocomplete="off" spellcheck="false" />
        </div>
      {:else if mode === 'globale'}
        <div class="form-grid">
          <div class="col">
            <div class="field">
              <label>Marca</label>
              <input bind:this={firstInput} bind:value={fMarca} on:keydown={keydown} autocomplete="off" spellcheck="false" />
            </div>
            <div class="field">
              <label>Autore</label>
              <input bind:value={fAutore} on:keydown={keydown} autocomplete="off" spellcheck="false" />
            </div>
            <div class="field">
              <label>Titolo</label>
              <input bind:value={fTitolo} on:keydown={keydown} autocomplete="off" spellcheck="false" />
            </div>
            <div class="field">
              <label>Distribuzione</label>
              <input bind:value={fDistribuzione} on:keydown={keydown} autocomplete="off" spellcheck="false" />
            </div>
          </div>
          <div class="col">
            <div class="field">
              <label>Sigla</label>
              <input bind:value={fSigla} on:keydown={keydown} autocomplete="off" spellcheck="false" class="input-sigla" />
            </div>
            <div class="field">
              <label>Esecutore</label>
              <input bind:value={fEsecutore} on:keydown={keydown} autocomplete="off" spellcheck="false" />
            </div>
            <div class="field">
              <label>Genere</label>
              <input bind:value={fGenere} on:keydown={keydown} autocomplete="off" spellcheck="false" class="input-genere" />
            </div>
          </div>
        </div>

      {:else if mode === 'marca'}
        <div class="field">
          <label>Marca</label>
          <input bind:this={firstInput} bind:value={fMarca} on:keydown={keydown} autocomplete="off" spellcheck="false" />
        </div>
      {:else if mode === 'autore'}
        <div class="field">
          <label>Autore</label>
          <input bind:this={firstInput} bind:value={fAutore} on:keydown={keydown} autocomplete="off" spellcheck="false" />
        </div>
      {:else if mode === 'esecutore'}
        <div class="field">
          <label>Esecutore</label>
          <input bind:this={firstInput} bind:value={fEsecutore} on:keydown={keydown} autocomplete="off" spellcheck="false" />
        </div>
      {:else if mode === 'titolo'}
        <div class="field">
          <label>Titolo</label>
          <input bind:this={firstInput} bind:value={fTitolo} on:keydown={keydown} autocomplete="off" spellcheck="false" />
        </div>
      {:else if mode === 'genere'}
        <div class="field">
          <label>Genere</label>
          <input bind:this={firstInput} bind:value={fGenere} on:keydown={keydown} autocomplete="off" spellcheck="false" />
        </div>
      {/if}

      <div class="actions">
        <button class="btn-cerca" on:click={cerca}>Cerca</button>
        <button class="btn-annulla" on:click={esci}>Annulla</button>
      </div>
    </div>
  </div>

<!-- ── RESULTS VIEW ── -->
{:else if view === 'results'}
  <Prodotti {title} {results} on:select={(e) => apriDettaglio(e.detail)} on:nuova={nuovaRicerca} on:close={esci} />

<!-- ── DETAIL VIEW ── -->
{:else if view === 'detail' && selected}
  <DettProd articolo={selected} on:back={tornaRisultati} on:close={esci} />
{/if}

<style>
  /* ── Panel (form view) ── */
  .panel {
    margin: 24px;
    width: 360px;
    border: 1px solid var(--border);
    border-radius: 6px;
    overflow: hidden;
    box-shadow: 0 4px 20px rgba(0, 0, 0, 0.12);
  }
  .panel.wide { width: 640px; }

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
    padding: 18px 16px;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  /* ── Globale 2-col grid ── */
  .form-grid {
    display: flex;
    gap: 20px;
  }
  .col { display: flex; flex-direction: column; gap: 12px; flex: 1; }

  /* ── Form field ── */
  .field { display: flex; flex-direction: column; gap: 4px; }

  label {
    font-size: var(--fs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--accent-hi);
  }

  input {
    background: var(--surface2);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 5px 8px;
    font-size: var(--fs);
    color: var(--text);
    outline: none;
    font-family: inherit;
    width: 100%;
  }
  input:focus { border-color: var(--accent); box-shadow: 0 0 0 2px rgba(124,58,237,0.2); }

  .input-sigla  { max-width: 120px; }
  .input-genere { max-width: 80px; }
  .input-code   { font-family: 'Courier New', monospace; letter-spacing: 0.05em; }

  /* ── Actions (form) ── */
  .actions { display: flex; gap: 10px; margin-top: 4px; }

  button {
    padding: 6px 20px;
    font-size: var(--fs);
    border-radius: 4px;
    cursor: pointer;
    border: 1px solid var(--border);
    font-family: inherit;
    transition: background 0.15s, color 0.15s;
  }

  .btn-cerca {
    background: var(--accent);
    color: #fff;
    border-color: var(--accent);
  }
  .btn-cerca:hover { background: var(--accent-hi); border-color: var(--accent-hi); }

  .btn-annulla {
    background: transparent;
    color: var(--muted);
  }
  .btn-annulla:hover { color: var(--text); background: var(--surface2); }
</style>
