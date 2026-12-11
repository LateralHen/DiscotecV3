# API Server — Riferimento

> Fonte di verità: `server/internal/api/router.go` e gli handler in `server/internal/api/`.
> Ultimo allineamento al codice: 2026-12-04.

Il server espone REST + WebSocket su `SERVER_ADDR` (default `:8080`). Nessun framework: stdlib `net/http` con il pattern routing di Go 1.22+ (`METODO /path/{param}`).

---

## Convenzioni generali

| Aspetto | Comportamento |
| --- | --- |
| Formato | JSON in ingresso e in uscita (`Content-Type: application/json`) |
| Autenticazione REST | Nessuna (LAN fidata, vedi `server/appunti.md`) |
| Autenticazione WS | Query param `token` = `WS_TOKEN` del server |
| Identificazione postazione | Header `X-Postazione` (es. `Cassa`). Se assente → `"sconosciuto"` nell'audit log |
| Errori | `{"error": "messaggio"}` con status HTTP appropriato |
| Scritture | Ogni scrittura riuscita genera una riga nell'audit log (vedi [operativita.md](operativita.md)) |
| Nomi campi | `snake_case` per i modelli DB; **eccezione:** la risposta di `/search` usa `Release` e `Source` (struct senza tag JSON) |

### Codici di stato usati

| Codice | Quando |
| --- | --- |
| `200 OK` | Letture riuscite |
| `201 Created` | `POST /inventory` |
| `204 No Content` | Upsert / update / delete riusciti, endpoint interni audit |
| `400 Bad Request` | `id` non numerico, body JSON non valido, parametri di ricerca mancanti |
| `401 Unauthorized` | WebSocket con token errato o mancante |
| `403 Forbidden` | Endpoint `/internal/*` chiamati da un IP diverso da `127.0.0.1` / `::1` |
| `404 Not Found` | Risorsa inesistente (anche `PUT /inventory/{id}` su id inesistente) |
| `500 Internal Server Error` | Errore DB o altro errore lato server |
| `503 Service Unavailable` | `/health` quando `gestionale_db` non risponde |

---

## Health

### `GET /health`

Verifica il ping su `gestionale_db` e lo stato dei backup.

```json
{
  "db": { "total_conns": 2, "idle_conns": 2, "acquired_conns": 0, "max_conns": 10 },
  "backup_status": "ok",
  "last_backup": "2026-12-04T13:00:05Z",
  "fallback_size": 0
}
```

| Campo | Significato |
| --- | --- |
| `backup_status` | `ok` = trovato `last-backup.txt` in `BACKUP_DIR`; `degraded` = ci sono file in `BACKUP_DIR_FALLBACK`; `unknown` = `BACKUP_DIR` non configurato o mai eseguito |
| `last_backup` | Contenuto di `BACKUP_DIR/last-backup.txt` (RFC3339 UTC). Omesso se assente |
| `fallback_size` | Numero di file in `BACKUP_DIR_FALLBACK` non ancora spostati sul disco separato |

---

## Releases (catalogo)

Il modello segue lo schema Discogs (vedi [database.md](database.md)). `release_id` è l'ID Discogs.

### `GET /releases`

| Query param | Tipo | Note |
| --- | --- | --- |
| `title` | string | `ILIKE '%title%'` |
| `country` | string | uguaglianza esatta |
| `limit` | int | se omesso o 0 → nessun limite |
| `offset` | int | usato solo con `limit` |

Risposta: array di `Release` (solo tabella `releases`, senza satelliti), ordinato per `title`.

```json
[{
  "release_id": 249504,
  "master_id": 96559,
  "master_is_main_release": true,
  "title": "Never Gonna Give You Up",
  "country": "UK",
  "released_raw": "1987",
  "released_date": null,
  "notes": null,
  "data_quality": "Correct"
}]
```

### `GET /releases/{id}`

Risposta: `ReleaseCompleto` = campi di `Release` + array satellite:

```json
{
  "release_id": 249504,
  "title": "...",
  "artists":     [{ "release_id": 249504, "artist_id": 72872, "artist_name": "Rick Astley", "anv": null, "join_phrase": null, "seq_no": 1 }],
  "genres":      [{ "release_id": 249504, "genre": "Pop", "seq_no": 1 }],
  "styles":      [{ "release_id": 249504, "style": "Synth-pop", "seq_no": 1 }],
  "labels":      [{ "release_id": 249504, "label_id": 895, "label_name": "RCA", "catno": "PB 41447", "seq_no": 1 }],
  "formats":     [{ "release_format_id": 1, "release_id": 249504, "name": "Vinyl", "qty": 1, "text_desc": null, "seq_no": 1 }],
  "identifiers": [{ "release_id": 249504, "identifier_type": "Barcode", "description": null, "value": "5012394144777", "seq_no": 1 }],
  "tracks":      [{ "track_id": 1, "release_id": 249504, "parent_track_id": null, "position_raw": "A", "title": "...", "duration_raw": "3:32", "track_type": null, "seq_no": 1 }]
}
```

`404` se non esiste.

### `POST /releases`

Crea **o sostituisce** una release completa (upsert). Body: `ReleaseCompleto`. Le tabelle satellite della release vengono cancellate e reinserite in transazione. `release_format_id` e `track_id` sono generati dal DB (valori nel body ignorati).

Risposta: `204`. Audit: `UPDATE release`.

### `DELETE /releases/{id}`

Cancella la release; le satelliti vanno via con `ON DELETE CASCADE`. Prima della cancellazione viene letto lo snapshot per l'audit.

Risposta: `204`, `404` se non esiste. Audit: `DELETE release`.

> ⚠️ `Mappa_Inventario.release_id` ha una FK **senza** `ON DELETE CASCADE`: cancellare una release che ha voci di inventario fallisce con `500`.

---

## Inventario (`Mappa_Inventario`)

### `GET /inventory`

| Query param | Tipo | Note |
| --- | --- | --- |
| `cliente` | string | `prenotato_da ILIKE '%cliente%'` |
| `release_id` | int | uguaglianza |
| `disponibili` | `1` / `true` | solo `giacenza > 0` |
| `limit`, `offset` | int | come sopra |

Risposta: array di `VoceInventario`, ordinato per `tmp_id`.

```json
[{
  "tmp_id": 12,
  "release_id": 249504,
  "prezzo_acquisto": 9.5,
  "iva": 22,
  "prezzo_vendita": 19.9,
  "giacenza": 2,
  "data_carico": "2026-11-30T00:00:00Z",
  "prenotato_da": null,
  "legacy_autore": null,
  "legacy_esecutore": null,
  "legacy_genere": null,
  "distribuzione": "NORMALE"
}]
```

### `GET /inventory/{id}`

Una voce per `tmp_id`. `404` se non esiste.

### `POST /inventory`

Body: `VoceInventario` (senza `tmp_id`). Risposta `201`:

```json
{ "tmp_id": 13 }
```

Audit: `UPDATE inventory`.

### `PUT /inventory/{id}`

Sostituisce **tutti** i campi modificabili (non è un PATCH: i campi omessi diventano `null`/`0`). Risposta `204`, `404` se non esiste. Audit: `UPDATE inventory`.

### `DELETE /inventory/{id}`

Risposta `204`, `404` se non esiste. Audit: `DELETE inventory` con snapshot precedente.

---

## Artisti e Etichette

Stessa forma per entrambe le risorse.

| Metodo | Path | Note |
| --- | --- | --- |
| `GET` | `/artists` | Tutti gli artisti ordinati per nome. **Nessuna paginazione né filtro** |
| `GET` | `/artists/{id}` | `404` se assente |
| `POST` | `/artists` | Upsert su `artist_id`. Body: `{artist_id, name, realname, profile, data_quality}`. `204` |
| `DELETE` | `/artists/{id}` | `204` / `404` |
| `GET` | `/labels` | Tutte le etichette ordinate per nome. **Nessuna paginazione né filtro** |
| `GET` | `/labels/{id}` | `404` se assente |
| `POST` | `/labels` | Upsert su `label_id`. Body: `{label_id, name, contactinfo, profile, data_quality}`. `204` |
| `DELETE` | `/labels/{id}` | `204` / `404` |

---

## Ricerca con fallback

### `GET /search`

| Query param | Note |
| --- | --- |
| `barcode` | Match esatto su `release_identifiers` con `identifier_type = 'Barcode'`. Ha la precedenza su `q` |
| `q` | Ricerca per titolo (`ILIKE '%q%'` in locale, `q=` sull'API Discogs). Max 20 risultati |

Almeno uno dei due è obbligatorio (`400` altrimenti).

Logica (`internal/services/lookup.go`): interroga in ordine **gestionale_db → discogs_db → API Discogs** e restituisce i risultati del **primo livello che trova qualcosa**. Un livello in errore viene saltato (loggato). Un livello non configurato (`DISCOGS_DB_URL` o `DISCOGS_TOKEN` assenti) viene ignorato.

Risposta (attenzione ai nomi PascalCase):

```json
[
  { "Release": { "release_id": 249504, "title": "...", "...": "..." }, "Source": "discogs_db" }
]
```

`Source` ∈ `gestionale` | `discogs_db` | `discogs_api`. Nessun risultato → `[]`.

> I risultati da `discogs_db` / `discogs_api` **non** vengono salvati automaticamente in `gestionale_db`: per farlo il client deve chiamare `POST /releases` con il `ReleaseCompleto`. Oggi non esiste un endpoint che restituisca il `ReleaseCompleto` da `discogs_db` o dall'API (le funzioni `db.DiscogsGetReleaseCompleto` e `discogs.Client.GetReleaseCompleto` esistono ma non sono esposte).

---

## WebSocket

### `GET /ws?token=<WS_TOKEN>&since=<seq>`

Canale **solo server → client**. Il client non deve inviare messaggi (la lettura serve solo a rilevare la disconnessione).

- `token` errato/mancante → `401` prima dell'upgrade. Attenzione: se `WS_TOKEN` non è impostato, il server logga "connessioni WS rifiutate" ma in realtà **accetta** chi si connette senza token (stringa vuota = stringa vuota). Vedi [stato-e-lacune.md](stato-e-lacune.md).
- `since` (opzionale): replay degli eventi con `seq > since` dal ring buffer (100 eventi, perso al riavvio).

Formato evento:

```json
{ "seq": 42, "type": "discogs_updated", "ts": "2026-12-04T10:32:00Z", "data": { "event": "import_completed", "dump_date": "20261201", "message": "Import completato: 20261201" } }
```

Tipi emessi oggi:

| `type` | Origine | `data` |
| --- | --- | --- |
| `discogs_updated` | `POST /internal/discogs-updated` | `{event, dump_date, message}`; `event` ∈ `download_started`, `import_completed`, `import_failed` |

Previsti ma **non ancora emessi**: `backup_ok`, `backup_degraded`, eventi di modifica inventario/catalogo per aggiornare gli altri client.

---

## Endpoint interni (solo localhost)

Rifiutati con `403` se la richiesta non arriva da `127.0.0.1` / `::1`.

| Metodo | Path | Azione | Risposta |
| --- | --- | --- | --- |
| `POST` | `/internal/discogs-updated` | Riceve notifiche dal daemon `discogs-import` e le inoltra via WS. Body max 4 KB: `{event, dump_date, message}` | `200` |
| `POST` | `/internal/audit/archive` | `Flush`: copia i file JSONL dell'audit nella tabella `audit_log` (idempotente) | `204` |
| `POST` | `/internal/audit/clear` | `Clear`: cancella i file `audit-*.log`. **Usare solo dopo un archive + backup riusciti** | `204` |

Esempio manuale dalla macchina server (PowerShell):

```powershell
Invoke-WebRequest -Method POST http://localhost:8080/internal/audit/archive
```

---

## Endpoint previsti dai flussi ma non ancora implementati

Dai flussi in [flow-client.md](flow-client.md) e dai `TODO` nel client:

| Funzione | Stato |
| --- | --- |
| Registrazione vendita (`POST /vendita` nel TODO di `Vendita.svelte`) | ❌ nessun endpoint, nessuna tabella vendite |
| Carico magazzino (incremento giacenza) | ⚠️ possibile solo con `PUT /inventory/{id}` sostituendo l'intera voce |
| Dettaglio release da discogs_db / API per precompilare la scheda | ❌ non esposto |
| Generazione EAN-13 interno per articoli senza barcode | ❌ |
| Ricerca per autore / esecutore / marca / genere | ❌ solo titolo e barcode |
| Fornitori, stampe | ❌ |
