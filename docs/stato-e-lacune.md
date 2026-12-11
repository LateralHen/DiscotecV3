# Stato del progetto e problemi noti

Fotografia del codice al **2026-12-04**, ricavata leggendo la repo. Sostituisce la sezione "Stato implementazione" del vecchio README, che elencava come "da fare" parti già completate.

---

## 1. Cosa è implementato

| Area | Stato | Dove |
| --- | --- | --- |
| Schema `gestionale_db` allineato a Discogs + `Mappa_Inventario` + `audit_log` | ✅ | `server/internal/db/schema_postgres.sql` |
| Layer DB (pgx, due pool, repository CRUD) | ✅ | `server/internal/db/` |
| API REST releases / artists / labels / inventory | ✅ | `server/internal/api/` |
| Ricerca a 3 livelli (gestionale → discogs_db → API) per titolo e barcode | ✅ | `server/internal/services/lookup.go`, `GET /search` |
| Client API Discogs | ✅ | `server/internal/discogs/client.go` |
| WebSocket hub con ring buffer e replay | ✅ | `server/internal/ws/` |
| Audit log JSONL + archiviazione in tabella | ✅ | `server/internal/audit/` |
| Scheduler backup con `pg_dump` e fallback | ✅ (vedi problemi) | `server/internal/audit/scheduler.go` |
| Daemon `discogs-import` (download, pipeline, checkpoint, notifiche) | ✅ | `server/cmd/discogs-import/` |
| Client Wails: topbar con menu, stato WS, config per postazione | ✅ | `client/` |
| Client: schermate Vendita, Ricerca, elenco Prodotti, Dettaglio | 🟡 solo UI su dati finti | `client/frontend/src/screens/` |

## 2. Cosa manca (rispetto ai flussi in `flow-client.md`)

| Funzione | Cosa serve |
| --- | --- |
| **Vendite** | Tabella vendite/movimenti, endpoint `POST /vendita` che decrementi la giacenza in transazione, storico, eventuale scontrino. Oggi non esiste nulla lato server |
| **Collegamento client ↔ server** | Un modulo `lib/api.ts` (previsto dal design) con `fetch` che invii sempre `X-Postazione`; sostituire i `MOCK` di Vendita e Ricerca |
| **Allineamento modelli client** | `lib/types.ts` (`Articolo`: marca, sigla, autore, esecutore, collocazione, scorta…) riprende i campi di DiscotecV2 e non corrisponde a `Release` + `VoceInventario` del server. Serve decidere dove vivono marca/sigla/collocazione/scorta nel nuovo schema |
| **Carico magazzino** | Schermata Magazzino; endpoint per incrementare la giacenza; endpoint che restituisca il `ReleaseCompleto` da `discogs_db`/API per precompilare la scheda e salvarlo nel gestionale |
| **Articoli senza barcode** | Generatore EAN-13 interno (prefisso dedicato + check digit) e convenzione per `release_id` di articoli non presenti su Discogs |
| **Ricerca per campo** | Il menu offre autore, esecutore, marca, genere; il server cerca solo per titolo e barcode |
| **Modifica scheda** | Schermata e controllo duplicati sul barcode |
| **Notifiche tra client** | Eventi WS quando cambia inventario/catalogo (oggi solo `discogs_updated`) |
| **Fornitori, Stampe, Servizio** | Voci di menu presenti senza funzionalità né modello dati |
| **Schermata errore config** | Il client non blocca l'uso se `config.json` manca (`Valid = false` ignorato) |
| **Migrazione dati da V2** | Lo script Python va riscritto per il nuovo schema |
| **E-commerce** | Sincronizzazione outbox e endpoint di verifica disponibilità pre-pagamento: decisi a livello architetturale, nessun codice |

## 3. Problemi noti nel codice

In ordine di importanza. Salvo dove indicato, sono solo documentati e non ancora corretti. Le correzioni del 2026-12-11 non sono ancora committate.

1. ~~**I test possono svuotare il DB di produzione.**~~ Corretto il 2026-12-11: i test su DB passano tutti da `internal/testdb`, che usa **solo** `DB_TEST_URL` (mai `DB_URL`). Se manca i test vengono saltati; se il nome del database non contiene `test` o coincide con quello di `DB_URL` il test fallisce prima di connettersi. In più `scripts/test-con-backup.ps1` fa un `pg_dump` del gestionale e del DB di test prima di lanciare la suite (vedi `setup-sviluppo.md` §6). Sistemati anche due test di `internal/api` che dipendevano da dati presenti nel DB (release 1, voce inventario 7).
2. ~~**Orari dei backup in UTC.**~~ Corretto il 2026-12-04: lo scheduler usa l'ora locale (`time.Now()`), slot 14:00 e 19:00 locali come in `server/appunti.md`.
3. ~~**`PG_DUMP_CONN` non ricade su `DB_URL`.**~~ Corretto il 2026-12-11: se `PG_DUMP_CONN` è vuota il server usa `DB_URL`; se mancano entrambe il backup viene annullato con un messaggio invece di lanciare `pg_dump` senza connessione.
4. ~~**Shutdown dell'importer su Windows.**~~ Corretto il 2026-12-11: su Windows il server termina `discogs-import.exe` con `Kill()` (il checkpoint rende l'interruzione sicura); altrove manda SIGTERM e, se dopo 10 secondi il processo è ancora vivo, lo uccide (`cmd/server/stop_windows.go`, `stop_other.go`).
5. ~~**Ricerca automatica del binario importer.**~~ Corretto il 2026-12-11: su Windows `findImportBin` cerca `discogs-import.exe` accanto all'eseguibile del server.
6. **Default di percorso Linux** (`/tmp/discotec-audit`, `/var/discotec/backup-fallback`) su un target Windows.
7. ~~**WebSocket senza token.**~~ Corretto il 2026-12-11: con `WS_TOKEN` vuoto `/ws` risponde sempre `401` (test `TestHandlerRejectsAllWhenTokenEmpty`).
8. **`discogs_import_status` mai scritta.** Lo spec prevede che il server la legga all'avvio per recuperare notifiche perse; nessun codice ci scrive o legge.
9. **Cancellare una release con inventario** fallisce con `500` per la FK su `Mappa_Inventario` (senza messaggio chiaro).
10. **`PUT /inventory/{id}` sostituisce tutto**: un client che invia solo i campi modificati azzera gli altri.
11. **Ricerca `ILIKE '%…%'`** non usa gli indici: lenta su `discogs_db`.
12. **Risposta di `/search` con chiavi PascalCase** (`Release`, `Source`) diversa dal resto dell'API.
13. **Backup e dump Discogs senza pulizia**: lo spazio su disco cresce senza limite.
14. **Binario nella repo.** `client/client` (≈5,7 MB) è presente nella cartella e non è coperto dal `.gitignore` (che esclude `*.exe` ma non un eseguibile senza estensione): verificare con `git ls-files client/client` e rimuoverlo dal tracking se c'è.
15. **Script Python storici** in `cmd/discogs-import/` e lo script di migrazione non allineato possono confondere: spostarli in `legacy/`.

## 4. Decisioni aperte

| Tema | Domanda |
| --- | --- |
| Formato eventi WS per i dati | Quali eventi emettere su modifica inventario/catalogo e con quale payload |
| ID articoli non-Discogs | Intervallo di `release_id` riservato (es. negativi) e prefisso EAN interno |
| Campi V2 nel nuovo modello | Dove salvare marca, sigla, collocazione, scorta, prezzo di listino |
| Vendite | Modello dati (testata + righe? movimenti di magazzino?), resi, prenotazioni (`prenotato_da`) |
| Retention backup | Quanti dump tenere e copia fuori sede |
| Avvio automatico server | Utilità di pianificazione o servizio Windows |
