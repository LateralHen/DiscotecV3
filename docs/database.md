# Database

> Fonte di verità: `server/internal/db/schema_postgres.sql` (gestionale) e `server/cmd/discogs-import/schema-postgres.sql` (discogs). Ultimo allineamento: 2026-12-04.

Un'unica istanza PostgreSQL (15+) sulla macchina CASSA ospita due database:

| Database | Contenuto | Chi scrive | Chi legge |
| --- | --- | --- | --- |
| `gestionale_db` | Catalogo del negozio (release, artisti, etichette), inventario, archivio audit | Server (API) | Server |
| `discogs_db` | Copia del dump mensile Discogs (labels, artists, masters, releases) | Solo `discogs-import` | Server (sola lettura, livello 2 della ricerca) |

Separarli permette di reimportare il dump mensile (ore di lavoro, decine di GB) senza toccare né bloccare i dati del negozio.

---

## 1. `gestionale_db`

Le tabelle musicali hanno **gli stessi nomi e colonne** di `discogs_db` (deciso nel piano `2026-04-29-schema-alignment-fallback-search.md`), così una release trovata su Discogs si copia nel gestionale senza trasformazioni. Rispetto a `discogs_db` mancano masters, video, crediti extra, aziende, alias ecc.

```mermaid
erDiagram
    releases ||--o{ release_artist_credits : "ON DELETE CASCADE"
    releases ||--o{ release_genres : "CASCADE"
    releases ||--o{ release_styles : "CASCADE"
    releases ||--o{ release_labels : "CASCADE"
    releases ||--o{ release_formats : "CASCADE"
    releases ||--o{ release_identifiers : "CASCADE"
    releases ||--o{ tracks : "CASCADE"
    releases ||--o{ Mappa_Inventario : "FK senza cascade"
    artists  ||..o{ release_artist_credits : "weak ref (no FK)"
    labels   ||..o{ release_labels : "weak ref (no FK)"

    releases {
        BIGINT release_id PK "ID Discogs"
        BIGINT master_id "weak ref"
        BOOLEAN master_is_main_release
        TEXT title
        TEXT country
        TEXT released_raw
        DATE released_date
        TEXT notes
        TEXT data_quality
    }
    Mappa_Inventario {
        BIGINT tmp_id PK "identity"
        BIGINT release_id FK
        NUMERIC prezzo_acquisto
        INTEGER iva
        NUMERIC prezzo_vendita
        INTEGER giacenza "default 0"
        DATE data_carico
        TEXT prenotato_da
        TEXT legacy_autore
        TEXT legacy_esecutore
        TEXT legacy_genere
        TEXT distribuzione
    }
    audit_log {
        BIGINT id PK
        UUID log_id UK
        TIMESTAMPTZ ts
        TEXT postazione
        TEXT action
        TEXT resource_type
        TEXT resource_id
        JSONB payload
    }
```

### Tabelle

| Tabella | Chiave | Note |
| --- | --- | --- |
| `artists` | `artist_id` (ID Discogs) | `name`, `realname`, `profile`, `data_quality` |
| `labels` | `label_id` (ID Discogs) | `name`, `contactinfo`, `profile`, `data_quality` |
| `releases` | `release_id` (ID Discogs) | `master_id` è un riferimento debole: il gestionale non salva i master |
| `release_artist_credits` | `(release_id, seq_no)` | `artist_id` debole: l'artista può non essere in `artists` |
| `release_genres`, `release_styles` | `(release_id, seq_no)` | |
| `release_labels` | `(release_id, seq_no)` | `label_id` debole, `catno` = numero di catalogo |
| `release_formats` | `release_format_id` identity | `name` (Vinyl, CD…), `qty`, `text_desc` |
| `release_identifiers` | `(release_id, seq_no)` | Barcode: `identifier_type = 'Barcode'`, `value` = codice |
| `tracks` | `track_id` identity | `parent_track_id` debole (sotto-tracce) |
| `Mappa_Inventario` | `tmp_id` identity | Le copie fisiche in negozio. I campi `legacy_*` conservano i dati di DiscotecV2 per articoli non collegati a una release |
| `audit_log` | `id`, `log_id` univoco | Archivio storico dell'audit, riempito a ogni backup |

### Indici

`releases(title)`, `releases(master_id)`, `artists(name)`, `labels(name)`, `release_artist_credits(artist_id)`, `release_labels(label_id)`, `release_identifiers(value)` (barcode), `Mappa_Inventario(release_id)`, `Mappa_Inventario(prenotato_da)`, `Mappa_Inventario(giacenza) WHERE giacenza > 0`, `audit_log(ts)`, `audit_log(resource_type, resource_id)`.

> Gli indici B-tree su `title`/`name` aiutano solo le ricerche per prefisso. Le query attuali usano `ILIKE '%testo%'`, che **non** sfrutta questi indici (scansione completa). Con il catalogo del negozio va bene; su `discogs_db` (milioni di release) la ricerca per titolo sarà lenta. Opzioni: `pg_trgm` + indice GIN, oppure passare a ricerca per prefisso (`ILIKE 'testo%'`) come previsto in `server/appunti.md`.

### Note sul modello

- **Identificativo delle release.** `release_id` è l'ID Discogs e non è generato dal DB. Per articoli che non esistono su Discogs (usato d'epoca, produzioni locali) serve una convenzione per gli ID — ad esempio un intervallo negativo — oltre all'EAN-13 interno descritto in [flow-client.md](flow-client.md#34-gestione-caso-limite-assenza-di-barcode). **Da decidere.**
- **Prezzi e IVA** sono per singola voce di inventario, non per release: la stessa release può avere più voci (es. nuovo e usato).
- **Vendite.** Non esiste una tabella vendite / movimenti di magazzino. Una vendita oggi potrebbe solo decrementare `giacenza` via `PUT /inventory/{id}`, senza storico (se non l'audit log).
- Non c'è un sistema di migrazioni: lo schema si applica a mano (decisione in `server/appunti.md`).

---

## 2. `discogs_db`

Schema completo del dump Discogs, convertito da SQLite (`schema.sql`, storico) a PostgreSQL (`schema-postgres.sql`).

| Gruppo | Tabelle |
| --- | --- |
| Artisti | `artists`, `artist_urls`, `artist_name_variations`, `artist_aliases`, `artist_memberships` |
| Etichette | `labels`, `label_urls`, `label_sublabels` |
| Master | `masters`, `master_genres`, `master_styles`, `master_artist_credits`, `master_videos` |
| Release | `releases`, `release_genres`, `release_styles`, `release_artist_credits`, `release_extraartist_credits`, `release_labels`, `release_formats`, `release_format_descriptions`, `release_identifiers`, `release_companies`, `release_videos` |
| Tracce | `tracks`, `track_artist_credits`, `track_extraartist_credits` |
| Stato | `discogs_import_status` (previsto per le notifiche mancate; **oggi nessuno ci scrive**) |

Ordine di import (rispetta le FK): labels → artists → masters → releases.

---

## 3. Creazione da zero

Da `psql` come superuser (Windows: "SQL Shell (psql)" installata con PostgreSQL):

```sql
CREATE ROLE discotec LOGIN PASSWORD 'PASSWORD';
CREATE DATABASE gestionale_db OWNER discotec ENCODING 'UTF8';
CREATE DATABASE discogs_db    OWNER discotec ENCODING 'UTF8';
```

Poi applicare gli schemi (dalla root della repo):

```bash
psql "postgres://discotec:PASSWORD@localhost:5432/gestionale_db" -f server/internal/db/schema_postgres.sql
psql "postgres://discotec:PASSWORD@localhost:5432/discogs_db"    -f server/cmd/discogs-import/schema-postgres.sql
```

Lo schema non è idempotente (`CREATE TABLE` senza `IF NOT EXISTS`): rilanciarlo su un DB esistente dà errore.

Opzionale ma consigliato: un ruolo in sola lettura per il server su `discogs_db`, così un bug non può sporcare il dump.

```sql
CREATE ROLE discotec_ro LOGIN PASSWORD 'PASSWORD';
GRANT CONNECT ON DATABASE discogs_db TO discotec_ro;
\c discogs_db
GRANT USAGE ON SCHEMA public TO discotec_ro;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO discotec_ro;
```

---

## 4. Migrazione da DiscotecV2

Lo script `server/internal/db/migrate_sqlite_to_postgres.py` copia il DB SQLite di V2 in PostgreSQL.

> ⚠️ **Lo script è rimasto allo schema precedente** (tabelle `Anagrafica_Artisti`, `Anagrafica_Etichette`, `Album_Dettagli`, …). Dopo l'allineamento allo schema Discogs (`artists`, `labels`, `releases`, …) **non funziona più** contro `schema_postgres.sql` attuale e va riscritto prima della migrazione definitiva. Va deciso anche come mappare gli articoli V2 senza `release_id` (i campi `legacy_*` di `Mappa_Inventario` nascono per questo).

---

## 5. Script storici in `cmd/discogs-import/`

| File | Stato |
| --- | --- |
| `schema.sql` | Schema SQLite originale, sostituito da `schema-postgres.sql` |
| `import_sqlite.py`, `importV2.py` | Prototipi Python dell'importer verso SQLite. Sostituiti da `importer.go` |
| `request.py` | Prova manuale dell'API Discogs per barcode (usa `DISCOGS_KEY`) |

Si possono spostare in una cartella `legacy/` o eliminare quando non servono più come riferimento.
