# Gestionale Negozio Discografia

Gestionale client-server per negozio di discografia con integrazione Discogs.

---

## Stack Tecnologico

| Componente | Scelta |
| --- | --- |
| Server | Go |
| Client | Go + Wails + Svelte |
| Database gestionale | PostgreSQL (`gestionale_db`) |
| Database Discogs | PostgreSQL separato (`discogs_db`) |
| Protocollo | REST + WebSocket |
| Backup | WAL archiving incrementale PostgreSQL |

---

## Architettura

- Server e DB girano sulla macchina principale del negozio, che funge anche da client
- Max 4 client connessi contemporaneamente in LAN
- **REST** per le operazioni CRUD
- **WebSocket** per notifiche real-time tra client (es. un client aggiorna l'inventario, gli altri si aggiornano)

### Due DB separati

- `gestionale_db` — dati del negozio, sempre disponibile
- `discogs_db` — dump Discogs, aggiornabile mensilmente senza bloccare il gestionale

---

## Sicurezza e Logging

- Nessuna autenticazione: rete LAN fidata
- Ogni postazione si identifica con un nome fisso (es. "Cassa", "Magazzino", "Ufficio")

### Audit Log — doppio sistema

| Layer | Cosa contiene | Scopo |
| --- | --- | --- |
| File separato | Log recenti (ultimi 90 giorni) | Salvagente: leggibile anche se il DB è giù |
| Tabella DB | Archivio storico (oltre 90 giorni) | Interrogabile con query, coperto dai backup WAL |

**Archiviazione automatica**
— il server sposta i log dal file alla tabella DB:

- Tutti i giorni alle **14:00** e alle **19:00**
- All'**avvio del server**: se un job previsto per oggi non è ancora stato eseguito, viene eseguito subito

Orario del negozio: lunedì-sabato 10:30-19:30 (i PC vengono spenti fuori orario).

Formato del log:

```bash
[giorno/ora]: Cassa ha aggiunto/modificato/cancellato il disco ...
```

---

## Integrazione Discogs

Approccio ibrido per aggirare il rate limit delle API (60 req/min):

1. Cerca prima in `discogs_db` (istantaneo, offline)
2. Solo se non trovato → 1 chiamata API Discogs
3. Il risultato viene salvato in locale per usi futuri

### Aggiornamento dump

- Discogs pubblica dump mensili gratuiti in XML compresso
- Import gestito da un tool CLI Go separato (`cmd/discogs-import`)
- Tabelle importate: `releases` + `masters`

---

## Ricerca nel catalogo

- Gli indici su `titolo` e `nome` artista coprono il caso d'uso reale (ricerca per prefisso)
- `LIKE '%parola%'` non è un caso d'uso significativo grazie alla struttura del catalogo (autore ed esecutore separati per ogni traccia)
- Full-text search (`tsvector`) non necessario allo stato attuale — rivalutare se emergono nuovi requisiti
- Ricerca per barcode: query esatta su `Album_Codici`, nessun problema di performance

---

## Struttura del Progetto

```bash
server/
├── cmd/
│   ├── server/           # entry point: go run ./cmd/server
│   └── discogs-import/   # tool CLI import dump mensile (da fare)
├── internal/
│   ├── api/              # handlers REST (net/http stdlib, Go 1.22+ pattern routing)
│   ├── db/               # connection pool, modelli, repository (pgx/v5)
│   ├── services/         # logica business (da fare)
│   └── ws/               # WebSocket hub (da fare)
```

---

## Decisioni Prese

- **Router HTTP**: stdlib `net/http` (Go 1.22+ pattern routing `METHOD /path/{param}`) — nessun framework esterno
- **Query layer**: `pgx/v5` diretto — nessun ORM
- **Migrations**: SQL manuale (`schema_postgres.sql`) — nessun tool di migration per ora

## Decisioni Aperte

- [ ] Formato eventi WebSocket
- [ ] Audit log: struttura del file e della tabella DB
