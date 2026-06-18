<script lang="ts">
  import { createEventDispatcher } from 'svelte'
  import type { Articolo } from '../lib/types'

  export let articolo: Articolo

  const dispatch = createEventDispatcher<{ back: void; close: void }>()
</script>

<div class="full-view">
  <div class="toolbar">
    <span class="toolbar-title">Dettaglio Articolo</span>
    <button class="btn-sec" on:click={() => dispatch('back')}>← Risultati</button>
    <button class="btn-sec" on:click={() => dispatch('close')}>Esci</button>
  </div>

  <div class="detail-scroll">
    <div class="detail-card">
      <div class="detail-section">
        <div class="drow">
          <div class="dfield wide">
            <label>Codice a barre</label>
            <input value={articolo.codice} readonly tabindex="-1" class="mono" />
          </div>
        </div>
      </div>

      <div class="detail-section">
        <div class="drow">
          <div class="dfield grow2">
            <label>Marca</label>
            <input value={articolo.marca} readonly tabindex="-1" />
          </div>
          <div class="dfield">
            <label>Sigla</label>
            <input value={articolo.sigla} readonly tabindex="-1" />
          </div>
          <div class="dfield narrow">
            <label>Tipo</label>
            <input value={articolo.tipo} readonly tabindex="-1" />
          </div>
          <div class="dfield narrow">
            <label>Quantità</label>
            <input value={articolo.quantita} readonly tabindex="-1" />
          </div>
        </div>
        <div class="drow">
          <div class="dfield grow2">
            <label>Autore</label>
            <input value={articolo.autore} readonly tabindex="-1" />
          </div>
          <div class="dfield grow2">
            <label>Esecutore</label>
            <input value={articolo.esecutore} readonly tabindex="-1" />
          </div>
        </div>
        <div class="drow">
          <div class="dfield full">
            <label>Titolo</label>
            <input value={articolo.titolo} readonly tabindex="-1" />
          </div>
        </div>
      </div>

      <div class="detail-section">
        <div class="drow">
          <div class="dfield grow2">
            <label>Distribuzione</label>
            <input value={articolo.distribuzione} readonly tabindex="-1" />
          </div>
          <div class="dfield">
            <label>Collocazione</label>
            <input value={articolo.collocazione} readonly tabindex="-1" />
          </div>
          <div class="dfield narrow">
            <label>Genere</label>
            <input value={articolo.genere} readonly tabindex="-1" />
          </div>
          <div class="dfield">
            <label>Data Disco</label>
            <input value={articolo.dataDisco} readonly tabindex="-1" />
          </div>
          <div class="dfield">
            <label>Data Uscita</label>
            <input value={articolo.dataUscita} readonly tabindex="-1" />
          </div>
        </div>
      </div>

      <div class="detail-section">
        <div class="drow">
          <div class="dfield narrow">
            <label>Esistenza</label>
            <input value={articolo.esistenza} readonly tabindex="-1" class:val-red={articolo.esistenza === 0} />
          </div>
          <div class="dfield">
            <label>Prezzo Listino</label>
            <input value={articolo.prezzoListino.toFixed(2) + ' €'} readonly tabindex="-1" />
          </div>
          <div class="dfield">
            <label>IVA</label>
            <input value={articolo.iva + '%'} readonly tabindex="-1" />
          </div>
          <div class="dfield narrow">
            <label>Scorta</label>
            <input value={articolo.scorta} readonly tabindex="-1" />
          </div>
        </div>
        <div class="drow">
          <div class="dfield grow2">
            <label>Cliente</label>
            <input value="" readonly tabindex="-1" />
          </div>
          <div class="dfield">
            <label>Prezzo Vendita</label>
            <input value={articolo.prezzo.toFixed(2) + ' €'} readonly tabindex="-1" class="val-accent" />
          </div>
        </div>
      </div>
    </div>
  </div>
</div>

<style>
  .full-view {
    height: 100%;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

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

  .btn-sec {
    padding: 4px 14px;
    font-size: var(--fs);
    background: transparent;
    color: var(--muted);
    border: 1px solid var(--border);
    border-radius: 4px;
    cursor: pointer;
    font-family: inherit;
  }
  .btn-sec:hover { color: var(--text); background: var(--surface2); }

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
    font-size: var(--fs);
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
  .dfield input.mono       { font-family: 'Courier New', monospace; font-size: var(--fs); color: var(--text); }
</style>
