<script lang="ts">
  import { createEventDispatcher } from 'svelte'
  import type { Articolo } from '../lib/types'

  export let title = 'Risultati'
  export let results: Articolo[] = []

  const dispatch = createEventDispatcher<{ select: Articolo; nuova: void; close: void }>()
</script>

<div class="full-view">
  <div class="toolbar">
    <span class="toolbar-title">{title}</span>
    <span class="count">{results.length} {results.length === 1 ? 'risultato' : 'risultati'}</span>
    <button class="btn-sec" on:click={() => dispatch('nuova')}>Nuova ricerca</button>
    <button class="btn-sec" on:click={() => dispatch('close')}>Esci</button>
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
            <tr on:click={() => dispatch('select', a)} class:zero={a.esistenza === 0}>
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

  .count {
    font-size: var(--fs-sm);
    color: var(--muted);
    margin-right: auto;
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

  .empty {
    padding: 40px 24px;
    color: var(--muted);
    font-size: var(--fs);
  }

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
    font-size: var(--fs);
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

  .mono { font-family: 'Courier New', monospace; font-size: var(--fs); letter-spacing: 0.03em; }
</style>
