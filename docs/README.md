# Documentazione DiscotecV3

Indice di tutta la documentazione della repo. In caso di dubbio **il codice è la fonte di verità**: i documenti di riferimento qui sotto sono stati allineati al codice il 2026-12-04; spec e piani sono storici e descrivono l'intenzione al momento in cui sono stati scritti.

---

## Riferimento (aggiornato)

| Documento | Contenuto |
| --- | --- |
| [`../README.md`](../README.md) | Panoramica, architettura, stack, avvio rapido |
| [`stato-e-lacune.md`](stato-e-lacune.md) | Cosa è fatto, cosa manca, problemi noti nel codice, decisioni aperte |
| [`api.md`](api.md) | Tutti gli endpoint REST, WebSocket e interni con parametri ed esempi |
| [`configurazione.md`](configurazione.md) | Variabili `.env` del server e dell'importer, `config.json` dei client |
| [`database.md`](database.md) | Schema di `gestionale_db` e `discogs_db`, creazione, migrazione da V2 |
| [`setup-sviluppo.md`](setup-sviluppo.md) | Prerequisiti, avvio di server/importer/client, test (con avvertenze) |
| [`operativita.md`](operativita.md) | Installazione in negozio, audit log, backup, ripristino, import Discogs |
| [`flow-client.md`](flow-client.md) | Flussi operatore: vendita, ricerca, carico magazzino, modifica scheda |

Template di configurazione: [`../server/.env.example`](../server/.env.example), [`../client/config.example.json`](../client/config.example.json).

## Note e decisioni originali

| Documento | Contenuto |
| --- | --- |
| [`../server/appunti.md`](../server/appunti.md) | Requisiti e decisioni iniziali (LAN fidata, postazioni, audit, ricerca per prefisso) |

## Design (spec) — storici

| Data | Documento | Stato |
| --- | --- | --- |
| 2026-04-28 | [`../server/docs/superpowers/specs/2026-04-28-discogs-import-design.md`](../server/docs/superpowers/specs/2026-04-28-discogs-import-design.md) | Implementato, tranne la tabella `discogs_import_status` |
| 2026-04-29 | [`superpowers/specs/2026-04-29-audit-log-backup-design.md`](superpowers/specs/2026-04-29-audit-log-backup-design.md) | Implementato (slot 14:00/19:00 ora locale; replay non implementato) |
| 2026-05-07 | [`superpowers/specs/2026-05-07-websocket-hub-design.md`](superpowers/specs/2026-05-07-websocket-hub-design.md) | Implementato; eventi `backup_*` non ancora emessi |
| 2026-05-12 | [`superpowers/specs/2026-05-12-audit-log-implementation.md`](superpowers/specs/2026-05-12-audit-log-implementation.md) | Note di implementazione dell'audit |
| 2026-05-12 | [`../client/docs/2026-05-12-client-design.md`](../client/docs/2026-05-12-client-design.md) | Parzialmente superato dal piano homepage-v1 (topbar con menu al posto di `Home.svelte`) |

## Piani di implementazione — storici

| Data | Documento | Stato |
| --- | --- | --- |
| 2026-04-29 | [`superpowers/plans/2026-04-29-schema-alignment-fallback-search.md`](superpowers/plans/2026-04-29-schema-alignment-fallback-search.md) | Completato |
| 2026-04-29 | [`superpowers/plans/2026-04-29-audit-log-backup.md`](superpowers/plans/2026-04-29-audit-log-backup.md) | Completato |
| 2026-06-07 | [`superpowers/plans/2026-06-07-client-homepage-v1.md`](superpowers/plans/2026-06-07-client-homepage-v1.md) | Completato; dopo sono state aggiunte le schermate mock |

## Altro

- [`../client/docs/mockup-homepage.html`](../client/docs/mockup-homepage.html) — mockup HTML della homepage.
