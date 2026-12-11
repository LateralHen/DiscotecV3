# Operatività: installazione, backup, ripristino

Manuale per chi gestisce la macchina del negozio. Descrive **come funziona oggi il codice** (allineato al 2026-12-04) e segnala dove serve ancora una decisione. Le parti marcate _Proposta_ non sono implementate.

---

## 1. Topologia in negozio

| Macchina | Cosa gira | Note |
| --- | --- | --- |
| **CASSA** (Windows 10) | PostgreSQL (`gestionale_db` + `discogs_db`), `server.exe`, `discogs-import.exe` (lanciato dal server), client `DiscotecV3.exe` | Deve avere un **secondo disco** per audit e backup |
| **UFFICIO** e altre postazioni (max 4 client) | Solo client `DiscotecV3.exe` + `config.json` | Raggiungono la cassa via LAN sulla porta `8080` |

Tutto resta in rete locale. Nessun servizio è esposto su Internet; l'unica connessione in uscita è quella verso Discogs (dump su S3 e API).

Orario del negozio: lun–sab 10:30–19:30. Fuori orario i PC sono spenti.

---

## 2. Installazione sulla CASSA

1. **PostgreSQL** 15+ (installer ufficiale per Windows). Annotare il percorso di `bin\` (serve per `pg_dump.exe`).
2. **Database e schemi**: vedi [database.md § 3](database.md#3-creazione-da-zero).
3. **Cartelle** (esempio con `D:` come disco separato):
   ```
   C:\discotec\                  server.exe, discogs-import.exe, .env
   C:\discotec\backup-fallback\  fallback backup (disco primario)
   D:\discotec\audit\            file JSONL audit
   D:\discotec\backup\           pg_dump + last-backup.txt
   D:\discotec\discogs-dumps\    dump Discogs + checkpoint (50+ GB liberi)
   ```
4. **`.env`** in `C:\discotec\` con percorsi Windows espliciti: vedi [configurazione.md](configurazione.md).
5. **Firewall di Windows**: consentire in ingresso TCP `8080` solo dalla rete privata.
6. **Avvio automatico** del server all'accensione. _Proposta_: Utilità di pianificazione → "All'avvio del computer", azione `C:\discotec\server.exe`, cartella di avvio `C:\discotec` (serve perché `.env` viene letto dalla cartella corrente). In alternativa un wrapper di servizio come NSSM.
7. **Client** sulla cassa e sulle altre postazioni: copiare `DiscotecV3.exe` e `config.json` (stesso `ws_token` del server, `server_url` con l'IP fisso della cassa).

> Dare alla CASSA un **IP fisso** (o una prenotazione DHCP nel router): i client lo hanno scritto in `config.json`.

---

## 3. Audit log

Ogni scrittura riuscita via API (release, artisti, etichette, inventario) aggiunge una riga JSON a `AUDIT_LOG_DIR\audit-AAAA-MM-GG.log`:

```json
{"log_id":"…uuid…","ts":"2026-12-04T10:45:03Z","postazione":"Cassa","action":"UPDATE","resource_type":"inventory","resource_id":"12","payload":{…}}
```

- `action`: `UPDATE` (creazioni e modifiche) o `DELETE`.
- `payload`: stato **dopo** per `UPDATE`, stato **prima** per `DELETE`.
- `postazione`: header `X-Postazione` della richiesta. Il client non lo invia ancora, quindi oggi vale sempre `"sconosciuto"`.
- Se la scrittura del file fallisce l'operazione **non** viene bloccata (errore solo nei log del server).

A ogni backup i file vengono copiati nella tabella `audit_log` (`Flush`) e poi cancellati (`Clear`). Il modello "file degli ultimi 90 giorni + tabella per lo storico" descritto in `server/appunti.md` è stato sostituito da questo: i file contengono solo ciò che è successo **dopo l'ultimo backup riuscito**.

---

## 4. Backup automatici

Implementati in `server/internal/audit/scheduler.go`. Partono solo se `BACKUP_DIR` è impostata.

### Quando

Slot alle **14:00 e 19:00 ora locale** del PC (fuso orario di Windows, quindi ora italiana con cambio solare/legale automatico). Se all'accensione uno slot risulta saltato, il backup parte subito.

Il file del dump prende il nome dall'ora locale (`backup-AAAAMMGG-14.sql`, `backup-AAAAMMGG-19.sql`); `last-backup.txt` e `/health` riportano invece l'istante in UTC (es. `18:00:05Z` = 19:00 in inverno).

### Ciclo di un backup

1. Prova a scrivere in `BACKUP_DIR`. Se non riesce usa `BACKUP_DIR_FALLBACK` (modalità **degraded**).
2. `Flush`: file audit → tabella `audit_log`. Se fallisce, stop (file intatti).
3. `pg_dump -f <dest>\backup-AAAAMMGG-HH.sql -d <PG_DUMP_CONN, o DB_URL se vuota>` (SQL in chiaro). Se fallisce, stop.
4. Se in degraded: stop qui (i file audit restano, `last-backup.txt` non aggiornato).
5. Altrimenti: `Clear` dei file audit, scrive `last-backup.txt`, sposta in `BACKUP_DIR` eventuali file rimasti nel fallback.

Viene salvato **solo `gestionale_db`**. `discogs_db` non è nel backup perché si ricostruisce dal dump Discogs.

### Controllo

- `GET http://<cassa>:8080/health` → `backup_status` (`ok` / `degraded` / `unknown`), `last_backup`, `fallback_size`.
- Log del server con prefisso `[backup]`.
- Manuale (solo dalla cassa): `POST http://localhost:8080/internal/audit/archive`, poi `pg_dump` a mano.

### Pulizia

I file `backup-*.sql` **non vengono mai cancellati**. _Proposta_: una regola di retention (es. tenere 14 giornalieri + 1 al mese) o almeno un controllo dello spazio libero.

### Copia fuori sede

Oggi i backup stanno solo nella cassa (due dischi). Un furto, un incendio o un ransomware li perde tutti insieme. _Proposta_: copia periodica su un disco USB che si porta a casa, o su un NAS in un altro locale.

---

## 5. Ripristino

Non esiste ancora uno script di replay dell'audit: le procedure sotto sono manuali.

### A. Guasto del disco primario / reinstallazione

1. Reinstallare PostgreSQL e creare `gestionale_db` **vuoto** (senza applicare lo schema: il dump lo contiene).
2. Ripristinare l'ultimo dump:
   ```bash
   psql "postgres://discotec:PASSWORD@localhost:5432/gestionale_db" -f D:\discotec\backup\backup-20261204-14.sql
   ```
3. Controllare `D:\discotec\audit\`: i file rimasti contengono le operazioni successive a quel dump. Vanno riapplicate in ordine di `ts`:
   - `UPDATE` di `release`/`artist`/`label` → rinviare il `payload` a `POST /releases` / `/artists` / `/labels`;
   - `UPDATE` di `inventory` → `PUT /inventory/{resource_id}` col `payload` (o `POST` se la voce non esiste: attenzione, il `tmp_id` cambierà);
   - `DELETE` → `DELETE /<risorsa>/{resource_id}`.
   Durante il replay, impostare `AUDIT_LOG_DIR` su una cartella temporanea per non rigenerare le stesse righe.
4. Ricostruire `discogs_db` lasciando lavorare `discogs-import` (ore).

### B. Errore logico (es. cancellazione per sbaglio)

1. Trovare in `audit_log` (o nei file JSONL) l'operazione sbagliata:
   ```sql
   SELECT ts, postazione, action, resource_type, resource_id
   FROM audit_log WHERE resource_type = 'inventory' AND resource_id = '12' ORDER BY ts;
   ```
2. Per un singolo record basta rinviare il `payload` della riga `DELETE` (stato precedente) alla API corrispondente.
3. Per danni estesi: ripristinare in un DB separato il dump precedente all'errore e riapplicare le operazioni fino al momento voluto, come in A.

_Proposta_: uno strumento `cmd/audit-replay` che automatizzi il punto 3 della procedura A.

---

## 6. Import Discogs

Il server lancia `discogs-import` all'avvio e lo rilancia se termina (attese 1, 5, poi 15 minuti).

- All'avvio e poi ogni 24 ore controlla se esiste il dump del mese (`discogs_AAAAMM01_*.xml.gz` su S3).
- Scarica i 4 file in `IMPORT_DATA_DIR` (decine di GB), poi importa labels → artists → masters → releases a batch da 2000 record.
- `checkpoint.json` salva l'avanzamento: spegnere il PC a metà import è sicuro, riprende da dove era.
- Notifica il server (`download_started`, `import_completed`, `import_failed`), che inoltra ai client via WebSocket.

Considerazioni:

- Il primo import completo può richiedere molte ore e si spalma su più giornate di apertura.
- I `.xml.gz` scaricati **non vengono cancellati** dopo l'import: vanno rimossi a mano o con una pulizia automatica (_Proposta_).
- Durante l'import `discogs_db` resta interrogabile, ma i dati sono un misto di vecchio e nuovo dump.
- Su Windows lo spegnimento "pulito" del sottoprocesso via `SIGTERM` non è supportato: vedi [stato-e-lacune.md](stato-e-lacune.md).

---

## 7. Checklist di controllo periodico

| Quando | Cosa |
| --- | --- |
| Ogni giorno | `/health` → `backup_status = ok` e `last_backup` di oggi |
| Ogni settimana | Spazio libero su `D:` (backup + dump Discogs) |
| Ogni mese | Prova di ripristino di un dump in un DB di test; esito dell'import Discogs nei log |
| Dopo ogni aggiornamento del server | Stessa versione di `server.exe` e `discogs-import.exe` nella stessa cartella |
