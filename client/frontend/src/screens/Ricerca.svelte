<script lang="ts">
  import { createEventDispatcher, onMount } from 'svelte'

  export let mode: 'globale' | 'marca' | 'autore' | 'esecutore' | 'titolo' | 'genere' = 'globale'
  export let serverUrl: string = ''

  const dispatch = createEventDispatcher()

  type Articolo = {
    codice: string; marca: string; sigla: string; autore: string
    esecutore: string; titolo: string; distribuzione: string
    collocazione: string; genere: string; tipo: string
    quantita: number; esistenza: number; prezzo: number
    prezzoListino: number; iva: number; scorta: number
    dataDisco: string; dataUscita: string
  }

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

  let fMarca = '', fSigla = '', fAutore = '', fEsecutore = '', fTitolo = '', fGenere = '', fDistribuzione = ''
  let firstInput: HTMLInputElement

  $: title = {
    globale: 'Ricerca Globale', marca: 'Ricerca per Marca', autore: 'Ricerca per Autore',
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
    } else if (mode === 'marca')     { res = fMarca.trim()     ? res.filter(a => match(a.marca,      fMarca))     : [] }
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

      {#if mode === 'globale'}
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
  <div class="full-view">
    <div class="toolbar">
      <span class="toolbar-title">{title}</span>
      <span class="count">{results.length} {results.length === 1 ? 'risultato' : 'risultati'}</span>
      <button class="btn-sec" on:click={nuovaRicerca}>Nuova ricerca</button>
      <button class="btn-sec" on:click={esci}>Esci</button>
    </div>

    {#if results.length === 0}
      <div class="empty">Nessun articolo trovato.</div>
    {:else}
      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Codice</th>
              <th>Marca</th>
              <th>Sigla</th>
              <th class="th-center">Esistenza</th>
              <th class="th-right">Prezzo</th>
            </tr>
          </thead>
          <tbody>
            {#each results as a}
              <tr on:click={() => apriDettaglio(a)} class:zero={a.esistenza === 0}>
                <td class="mono">{a.codice}</td>
                <td>{a.marca}</td>
                <td>{a.sigla}</td>
                <td class="td-center">{a.esistenza}</td>
                <td class="td-right">{a.prezzo.toFixed(2)} €</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

<!-- ── DETAIL VIEW ── -->
{:else if view === 'detail' && selected}
  <div class="full-view">
    <div class="toolbar">
      <span class="toolbar-title">Dettaglio Articolo</span>
      <button class="btn-sec" on:click={tornaRisultati}>← Risultati</button>
      <button class="btn-sec" on:click={esci}>Esci</button>
    </div>

    <div class="detail-scroll">
      <div class="detail-card">
        <div class="detail-section">
          <div class="drow">
            <div class="dfield wide">
              <label>Codice a barre</label>
              <input value={selected.codice} readonly tabindex="-1" class="mono" />
            </div>
          </div>
        </div>

        <div class="detail-section">
          <div class="drow">
            <div class="dfield grow2">
              <label>Marca</label>
              <input value={selected.marca} readonly tabindex="-1" />
            </div>
            <div class="dfield">
              <label>Sigla</label>
              <input value={selected.sigla} readonly tabindex="-1" />
            </div>
            <div class="dfield narrow">
              <label>Tipo</label>
              <input value={selected.tipo} readonly tabindex="-1" />
            </div>
            <div class="dfield narrow">
              <label>Quantità</label>
              <input value={selected.quantita} readonly tabindex="-1" />
            </div>
          </div>
          <div class="drow">
            <div class="dfield grow2">
              <label>Autore</label>
              <input value={selected.autore} readonly tabindex="-1" />
            </div>
            <div class="dfield grow2">
              <label>Esecutore</label>
              <input value={selected.esecutore} readonly tabindex="-1" />
            </div>
          </div>
          <div class="drow">
            <div class="dfield full">
              <label>Titolo</label>
              <input value={selected.titolo} readonly tabindex="-1" />
            </div>
          </div>
        </div>

        <div class="detail-section">
          <div class="drow">
            <div class="dfield grow2">
              <label>Distribuzione</label>
              <input value={selected.distribuzione} readonly tabindex="-1" />
            </div>
            <div class="dfield">
              <label>Collocazione</label>
              <input value={selected.collocazione} readonly tabindex="-1" />
            </div>
            <div class="dfield narrow">
              <label>Genere</label>
              <input value={selected.genere} readonly tabindex="-1" />
            </div>
            <div class="dfield">
              <label>Data Disco</label>
              <input value={selected.dataDisco} readonly tabindex="-1" />
            </div>
            <div class="dfield">
              <label>Data Uscita</label>
              <input value={selected.dataUscita} readonly tabindex="-1" />
            </div>
          </div>
        </div>

        <div class="detail-section">
          <div class="drow">
            <div class="dfield narrow">
              <label>Esistenza</label>
              <input value={selected.esistenza} readonly tabindex="-1" class:val-red={selected.esistenza === 0} />
            </div>
            <div class="dfield">
              <label>Prezzo Listino</label>
              <input value={selected.prezzoListino.toFixed(2) + ' €'} readonly tabindex="-1" />
            </div>
            <div class="dfield">
              <label>IVA</label>
              <input value={selected.iva + '%'} readonly tabindex="-1" />
            </div>
            <div class="dfield narrow">
              <label>Scorta</label>
              <input value={selected.scorta} readonly tabindex="-1" />
            </div>
          </div>
          <div class="drow">
            <div class="dfield grow2">
              <label>Cliente</label>
              <input value="" readonly tabindex="-1" />
            </div>
            <div class="dfield">
              <label>Prezzo Vendita</label>
              <input value={selected.prezzo.toFixed(2) + ' €'} readonly tabindex="-1" class="val-accent" />
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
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
    font-size: var(--fs-xs);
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
  input[readonly] { color: var(--muted); cursor: default; }

  .input-sigla  { max-width: 120px; }
  .input-genere { max-width: 80px; }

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

  /* ── Full view (results / detail) ── */
  .full-view {
    height: 100%;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  /* ── Toolbar ── */
  .toolbar {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 16px;
    background: var(--surface);
    border-bottom: 1px solid var(--border);
    flex-shrink: 0;
  }

  .toolbar-title {
    font-size: var(--fs);
    font-weight: 600;
    color: var(--accent-hi);
    margin-right: 4px;
  }

  .count {
    font-size: var(--fs-sm);
    color: var(--muted);
    margin-right: auto;
  }

  .btn-sec {
    padding: 4px 14px;
    font-size: var(--fs-sm);
    background: transparent;
    color: var(--muted);
    border: 1px solid var(--border);
    border-radius: 4px;
  }
  .btn-sec:hover { color: var(--text); background: var(--surface2); }

  /* ── Empty state ── */
  .empty {
    padding: 40px 24px;
    color: var(--muted);
    font-size: var(--fs);
  }

  /* ── Table ── */
  .table-wrap {
    flex: 1;
    overflow-y: auto;
    overflow-x: auto;
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--fs);
  }

  thead {
    position: sticky;
    top: 0;
    background: var(--surface);
    z-index: 1;
  }

  th {
    padding: 7px 12px;
    text-align: left;
    font-size: var(--fs-xs);
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--muted);
    border-bottom: 1px solid var(--border);
    white-space: nowrap;
  }
  .th-center { text-align: center; }
  .th-right  { text-align: right; }

  td {
    padding: 6px 12px;
    border-bottom: 1px solid var(--border);
    color: var(--text);
    white-space: nowrap;
  }
  .td-center { text-align: center; }
  .td-right  { text-align: right; }

  tr:hover td { background: rgba(124, 58, 237, 0.08); cursor: pointer; }
  tr.zero td  { color: var(--muted); }

  .mono { font-family: 'Courier New', monospace; font-size: var(--fs-sm); letter-spacing: 0.03em; }

  /* ── Detail ── */
  .detail-scroll {
    flex: 1;
    overflow-y: auto;
    padding: 20px 24px;
  }

  .detail-card {
    max-width: 900px;
    display: flex;
    flex-direction: column;
    gap: 0;
  }

  .detail-section {
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 16px 0;
    border-bottom: 1px solid var(--border);
  }
  .detail-section:last-child { border-bottom: none; }

  .drow {
    display: flex;
    gap: 12px;
    align-items: flex-end;
    flex-wrap: wrap;
  }

  .dfield {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 80px;
  }
  .dfield.grow2 { flex: 2; }
  .dfield.wide  { flex: 0 0 280px; }
  .dfield.full  { flex: 1 1 100%; }
  .dfield.narrow { flex: 0 0 80px; }

  .dfield label {
    font-size: var(--fs-tiny);
    font-weight: 600;
    letter-spacing: 0.07em;
    text-transform: uppercase;
    color: var(--accent-hi);
    white-space: nowrap;
  }

  .dfield input {
    background: var(--surface2);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 5px 8px;
    font-size: var(--fs);
    color: var(--muted);
    outline: none;
    font-family: inherit;
    width: 100%;
    cursor: default;
  }

  .dfield input.val-red    { color: var(--red); }
  .dfield input.val-accent { color: var(--accent-hi); font-weight: 600; }
  .dfield input.mono       { font-family: 'Courier New', monospace; font-size: var(--fs-sm); color: var(--text); }
</style>
