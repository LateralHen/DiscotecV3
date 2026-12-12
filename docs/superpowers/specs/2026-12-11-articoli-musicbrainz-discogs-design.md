# Design: catalogo relazionale, MusicBrainz come fonte, Discogs come servizio

> Stato: **proposta**, da rileggere prima di toccare il codice.
> Data: 2026-12-11 (rivisto lo stesso giorno: schema relazionale semplificato).
> Sostituisce le parti di modello dati basate su `releases` + `Mappa_Inventario` e l'uso di `discogs_db`.

---

## 1. Problema

- Il gestionale è costruito attorno allo schema Discogs (`releases` e satelliti) con l'inventario in `Mappa_Inventario`. I campi che il negozio usa da 20 anni non ci stanno: ne sono la prova i campi `legacy_autore`, `legacy_esecutore`, `legacy_genere`.
- La V2 ha l'errore opposto: **una sola tabella** di 21 campi di testo, con marca, autore, genere ripetuti e scritti ogni volta in modo diverso.
- Discogs non è affidabile per la **musica classica**: mescola compositore, interpreti e crediti. Il negozio considera Presto Music il riferimento per la struttura dei dati (prodotto → opere → compositore → interpreti con ruolo), ma Presto non offre dati riutilizzabili e vieta scraping e text and data mining.
- **MusicBrainz** ha la stessa struttura di Presto, anche più dettagliata, dati liberi (CC0) e dump in formato PostgreSQL.
- La **connessione internet del negozio è instabile** (zona della città giudiziaria di Roma). Tutto ciò che serve per lavorare deve funzionare senza internet; quello che dipende da internet deve poter aspettare.

## 2. Decisioni

| # | Decisione |
| --- | --- |
| D1 | Il gestionale ha uno **schema relazionale proprio**: anagrafiche (etichette, artisti, generi, formati), catalogo (`prodotti` e i loro artisti con il ruolo), negozio (giacenze, vendite) e un registro unico delle operazioni (`audit_log`). Non copia la forma di nessuna fonte esterna. |
| D2 | **MusicBrainz** è la fonte per l'autocompletamento: un database separato `musicbrainz_db`, **solo core**, **sola lettura**, interrogato dal server con SQL. Niente Solr, niente server MusicBrainz. |
| D3 | I dati trovati su MusicBrainz vengono **copiati** nel gestionale. Il gestionale non dipende da `musicbrainz_db`: se il dump si rompe o cambia, i dati del negozio restano. |
| D4 | Ogni prodotto ha tre identificativi: `id` interno (chiave), `mb_release_id` (da dove sono stati copiati i dati, solo testo, nessuna FK) e `discogs_release_id` (per vendere, facoltativo). |
| D5 | **Discogs** non si scarica più: si usa solo la sua API (ricerca del `release_id`, annunci, ordini). Si eliminano `discogs_db` e il daemon `discogs-import`. |
| D6 | Del **mercato Discogs** si tiene una **copia locale** (cosa è in vendita, a che prezzo, in che stato). Le modifiche verso Discogs passano da una coda (outbox) e la sincronizzazione avviene quando c'è connessione, confrontando lo stato locale con quello remoto. |
| D7 | **Presto Music** si usa solo come consultazione manuale: un pulsante nella scheda apre il sito già filtrato per barcode o sigla. Nessun accesso automatico. |
| D8 | La UX del client resta quella della V2 (menu, pannelli, tasti). La scheda mostra Marca, Autore, Esecutore come oggi: il server li compone leggendo le tabelle. |

## 3. Database

### 3.0 Panoramica

| Blocco | Tabella | Cosa rappresenta |
| --- | --- | --- |
| Anagrafiche | `etichette` | Le case discografiche (una riga per etichetta). |
| | `artisti` | Compositori, direttori, orchestre, solisti, gruppi. |
| | `generi` | Classica, Jazz, Pop… |
| | `formati` | CD, LP, MC, DVD… |
| | `fornitori` | **Legacy**: la tabella Fornitori della V2 (dal programma dei primi anni '90), importata così com'è. Non è collegata a niente e nessuno la riempie. |
| Catalogo | `prodotti` | Un disco come edizione pubblicata: barcode, titolo, etichetta, sigla, formato, genere. Solo dati descrittivi, niente prezzi né giacenza. |
| | `prodotto_artisti` | Gli artisti di un prodotto, ognuno con il suo ruolo (compositore, direttore, orchestra, esecutore…). Sostituisce Autore ed Esecutore della V2. |
| Negozio | `giacenze` | Quanti pezzi ci sono, prezzo di acquisto, prezzo di vendita, IVA. Una riga per prodotto. |
| | `prenotazioni` | Chi ha prenotato un disco. Parte vuota: il campo Cliente della V2 contiene sigle, non nomi. |
| | `vendite` | Uno scontrino del gestionale: data e ora, numero dello scontrino fiscale se riportato. Ogni Conferma in Vendita è una vendita. |
| | `vendita_righe` | Cosa è stato venduto: prodotto, quantità, prezzo. |
| Sistema | `audit_log` | Esiste già. Diventa il **registro di tutto quello che succede** nel gestionale: carichi, vendite, resi, correzioni, schede create o modificate. La scrive il server; l'operatore non la vede. |

```mermaid
erDiagram
    etichette ||--o{ prodotti : ""
    formati ||--o{ prodotti : ""
    generi ||--o{ prodotti : ""
    prodotti ||--o{ prodotto_artisti : ""
    artisti ||--o{ prodotto_artisti : ""
    prodotti ||--|| giacenze : ""
    prodotti ||--o{ prenotazioni : ""
    vendite ||--|{ vendita_righe : ""
    prodotti ||--o{ vendita_righe : ""
```

Più avanti si aggiungono `prodotto_opere` / `opera_artisti` (passo 4) e `discogs_annunci` / `discogs_outbox` (passo 5). `musicbrainz_db` è un database separato in sola lettura.

### 3.1 Anagrafiche

```sql
CREATE TABLE etichette (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome         TEXT NOT NULL UNIQUE,
    mb_label_id  UUID
);

CREATE TABLE artisti (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome          TEXT NOT NULL,
    tipo          TEXT,                 -- persona | gruppo | orchestra | coro | …
    mb_artist_id  UUID
);
CREATE INDEX idx_artisti_nome ON artisti (nome);

CREATE TABLE generi (
    id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome  TEXT NOT NULL UNIQUE
);

CREATE TABLE formati (
    id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome  TEXT NOT NULL UNIQUE
);

-- Legacy: copia della tabella Fornitori della V2, non collegata.
CREATE TABLE fornitori (
    fornitore        TEXT,
    ragione_sociale  TEXT,
    indirizzo        TEXT,
    comune           TEXT,
    cap              TEXT,
    provincia        TEXT,
    partita_iva      TEXT,
    prefisso         TEXT,
    telefono         TEXT,
    prefisso_fax     TEXT,
    fax              TEXT
);
```

`artisti.nome` non è UNIQUE: esistono omonimi. La deduplicazione si fa con MusicBrainz (`mb_artist_id`).

### 3.2 Catalogo

```sql
CREATE TABLE prodotti (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    codice              TEXT NOT NULL UNIQUE,   -- EAN come testo (13 cifre)
    titolo              TEXT,
    etichetta_id        BIGINT REFERENCES etichette(id),
    sigla               TEXT,                   -- numero di catalogo
    formato_id          BIGINT REFERENCES formati(id),
    quantita_supporti   INTEGER NOT NULL DEFAULT 1,
    genere_id           BIGINT REFERENCES generi(id),
    data_disco          TEXT,                   -- testo libero come nella V2
    data_uscita         TEXT,
    -- Campi legacy della V2: si conservano per non perdere dati, significato da chiarire
    -- (vedi docs/v2-dati-da-chiarire.md). Si potranno correggere o togliere in seguito.
    distribuzione       TEXT,
    collocazione        TEXT,
    scorta              INTEGER,
    segno_cliente       TEXT,                   -- campo "Cliente" della V2: sigle (DSG, *, VE…), non nomi
    mb_release_id       UUID,                   -- D4: nessuna FK
    discogs_release_id  BIGINT,                 -- D4: nessuna FK
    stato_mb            TEXT NOT NULL DEFAULT 'da_verificare',
                        -- da_verificare | abbinato_auto | abbinato_manuale | non_trovato
    creato_il           TIMESTAMPTZ NOT NULL DEFAULT now(),
    aggiornato_il       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_prodotti_etichetta_sigla ON prodotti (etichetta_id, sigla);
CREATE INDEX idx_prodotti_sigla           ON prodotti (sigla);
CREATE INDEX idx_prodotti_stato_mb        ON prodotti (stato_mb) WHERE stato_mb <> 'abbinato_manuale';

CREATE TABLE prodotto_artisti (
    prodotto_id  BIGINT  NOT NULL REFERENCES prodotti(id) ON DELETE CASCADE,
    artista_id   BIGINT  NOT NULL REFERENCES artisti(id),
    ruolo        TEXT    NOT NULL,   -- autore | esecutore | compositore | direttore | orchestra | solista | …
    posizione    INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (prodotto_id, artista_id, ruolo)
);
CREATE INDEX idx_prodotto_artisti_artista ON prodotto_artisti (artista_id);
```

I dati migrati dalla V2 usano i ruoli `autore` ed `esecutore`, fedeli ai campi di origine; quando un prodotto viene abbinato a MusicBrainz i ruoli diventano quelli precisi (compositore, direttore, orchestra…).

### 3.3 Negozio

```sql
CREATE TABLE giacenze (
    prodotto_id      BIGINT PRIMARY KEY REFERENCES prodotti(id) ON DELETE CASCADE,
    esistenza        INTEGER NOT NULL DEFAULT 0,
    prezzo_acquisto  NUMERIC(10,2),     -- "PrezzoListino" della V2
    prezzo_vendita   NUMERIC(10,2),
    iva              INTEGER,
    aggiornato_il    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE prenotazioni (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    prodotto_id  BIGINT NOT NULL REFERENCES prodotti(id) ON DELETE CASCADE,
    cliente      TEXT NOT NULL,
    data         DATE NOT NULL DEFAULT current_date,
    note         TEXT
);
```

Una sola riga di giacenza per prodotto: due copie dello stesso disco sono `esistenza = 2`.

### 3.4 Storico vendite

Ogni Conferma nel pannello Vendita è una **vendita** (lo "scontrino" del gestionale) con la sua riga. Lo scontrino fiscale **non** lo emette il gestionale: lo fa il registratore di cassa. Si vende solo alla cassa, quindi niente postazione.

```sql
CREATE TABLE vendite (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    data_ora       TIMESTAMPTZ NOT NULL DEFAULT now(),
    rif_scontrino  TEXT,                                 -- facoltativo: non sempre viene riportato
    canale         TEXT NOT NULL DEFAULT 'negozio'       -- negozio | discogs (passo 5), lo imposta il server
);

CREATE TABLE vendita_righe (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    vendita_id       BIGINT NOT NULL REFERENCES vendite(id) ON DELETE CASCADE,
    prodotto_id      BIGINT NOT NULL REFERENCES prodotti(id),
    quantita         INTEGER NOT NULL,       -- negativa = reso
    prezzo_unitario  NUMERIC(10,2),          -- copiato al momento della vendita
    iva              INTEGER
);
CREATE INDEX idx_vendite_data        ON vendite (data_ora);
CREATE INDEX idx_vendita_righe_prod  ON vendita_righe (prodotto_id);
```

- Salvare la vendita, scrivere la riga, scalare `giacenze.esistenza` e scrivere il registro avvengono **nella stessa transazione**.
- Il prezzo si copia nella riga: se poi il prodotto viene riprezzato, lo storico resta corretto.
- Niente raggruppamento automatico (per esempio per minuto): due clienti di fila finirebbero nello stesso scontrino.
- La struttura testata + righe resta perché un ordine Discogs (passo 5) può contenere più prodotti.

### 3.5 Registro delle operazioni (`audit_log`)

Niente tabella dei movimenti a parte: il registro è l'`audit_log` che il server ha già (file JSONL + tabella, con data e ora, postazione, azione, risorsa, dati prima e dopo).

- **Ogni** operazione che cambia i dati scrive una riga, nella stessa transazione: carico, vendita, reso, correzione della giacenza, nuova scheda, modifica, cancellazione.
- Ogni riga ha anche una **descrizione leggibile**, per esempio "caricati 5 pezzi di 0028941505025 – SINFONIE 5 & 7" o "venduto 1 pezzo di 0028941505025 a 12,90 €".
- L'operatore non lo vede. Se servirà consultarlo, una schermata andrà sotto *Servizio*.

### 3.6 Dettaglio per opera (passo 4)

```sql
CREATE TABLE prodotto_opere (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    prodotto_id     BIGINT NOT NULL REFERENCES prodotti(id) ON DELETE CASCADE,
    posizione       INTEGER NOT NULL,
    titolo          TEXT NOT NULL,
    catalogo_opera  TEXT,                       -- BWV 1007, Op. 67, …
    mb_work_id      UUID
);

CREATE TABLE opera_artisti (
    opera_id    BIGINT NOT NULL REFERENCES prodotto_opere(id) ON DELETE CASCADE,
    artista_id  BIGINT NOT NULL REFERENCES artisti(id),
    ruolo       TEXT NOT NULL,                  -- compositore | direttore | orchestra | solista | coro | …
    strumento   TEXT,
    PRIMARY KEY (opera_id, artista_id, ruolo)
);
```

Si riempiono copiando da MusicBrainz: le tracce di una release vengono raggruppate per opera (`recording → work`), con compositore e interpreti presi dalle relazioni.

### 3.7 `musicbrainz_db`

- Solo le tabelle core necessarie alla ricerca e alla copia: release e release group, etichette e numeri di catalogo, medium e tracce, incisioni, opere, artisti e artist credit, relazioni (compositore, interpreti, link a Discogs).
- Indici solo sulle colonne di ricerca: barcode, numero di catalogo, etichetta. Ricerca testuale tollerante agli errori, se servirà, con `pg_trgm` su poche colonne.
- Aggiornamento: **una volta al mese**, sostituendo il database con un dump nuovo (a mano o pianificato). Il gestionale non se ne accorge (D3).
- Spazio: da misurare all'import; il mirror completo senza ricerca indicizzata è indicato in circa 60 GB, il solo core è meno.

## 4. Inserimento e autocompletamento

1. L'operatore legge il **barcode** oppure, per i dischi senza, scrive **marca e sigla** (o autore e titolo).
2. Il server cerca, nell'ordine:
   1. tra i `prodotti` (il disco c'è già → si apre la sua scheda);
   2. in `musicbrainz_db`, in locale e senza internet;
   3. facoltativo, solo con connessione: API di MusicBrainz e di Discogs.
3. Una corrispondenza precompila la scheda; con più corrispondenze l'operatore sceglie.
4. L'operatore controlla, corregge e salva: i dati vengono **copiati** nel gestionale (prodotto, etichetta, artisti con ruolo; al passo 4 anche le opere) con `mb_release_id` e, se presente nei link di MusicBrainz, `discogs_release_id`.
5. Pulsante **"Cerca su Presto"**: apre il browser sul sito di Presto con la ricerca impostata (D7).

### 4.1 Schermata Carico

Nella V2 la merce si carica in due modi: con una quantità negativa nel pannello Vendita, oppure correggendo l'esistenza nella scheda di ogni articolo dopo averlo cercato. Nella V3 si aggiunge una schermata apposita, **Carico**, pensata per il lettore di barcode. Nella barra dei menu è una voce principale accanto a **Vendita** (Vendita da una parte, Carico dall'altra):

1. L'operatore spara il barcode (o scrive marca e sigla).
2. Il server cerca tra i `prodotti`.
3. **Il prodotto esiste**: la schermata mostra marca, sigla, titolo ed esistenza attuale e chiede conferma per aggiungere la quantità (predefinita 1). Con la conferma: `esistenza` aumenta e si scrive la riga nel registro (`audit_log`), nella stessa transazione.
4. **Il prodotto non esiste**: la schermata chiede se creare una nuova scheda. Se sì, si apre la scheda vuota con il codice già scritto e l'autocompletamento da MusicBrainz; al salvataggio nasce il nuovo prodotto con l'esistenza caricata e la riga nel registro.
5. Il cursore torna sul campo codice, pronto per il disco successivo.

Stessi tasti della V2: Invio per cercare, Conferma o Spazio per confermare, Esc per annullare.

## 5. Migrazione dalla V2 e sistemazione dei dati

### 5.1 Corrispondenza dei campi

| V2 (`Articoli`) | V3 |
| --- | --- |
| `Codice` | `prodotti.codice`, testo a 13 cifre (gli zeri iniziali tornano) |
| `Marca` | `etichette` (una riga per nome distinto) → `prodotti.etichetta_id` |
| `Sigla` | `prodotti.sigla` |
| `Autore` | `artisti` → `prodotto_artisti` con ruolo `autore` |
| `Esecutore` | `artisti` → `prodotto_artisti` con ruolo `esecutore` |
| `Titolo` | `prodotti.titolo` |
| `Tipo` | `formati` → `prodotti.formato_id` |
| `Quantità` | `prodotti.quantita_supporti` |
| `Genere` | `generi` → `prodotti.genere_id` |
| `DataFC`, `DataUscita` | `prodotti.data_disco`, `prodotti.data_uscita` |
| `Distribuzione` | `prodotti.distribuzione` (legacy, non si modifica) |
| `Esistenza` | `giacenze.esistenza` |
| `PrezzoListino` | `giacenze.prezzo_acquisto` |
| `PrezzoVendita` | `giacenze.prezzo_vendita` |
| `Iva` | `giacenze.iva` |
| `Cliente` | `prodotti.segno_cliente` (legacy: sono sigle, non nomi di clienti) |
| `Collocazione`, `Scorta` | `prodotti.collocazione`, `prodotti.scorta` (legacy) |
| `DataCarico`, `Riordina` | non si migrano (sempre vuoti / sempre `False`) |
| tabella `Fornitori` | `fornitori`, così com'è |
| tabella `Venduti` | **non si migra**: esportata in un CSV a parte |

### 5.2 Note

- I valori di testo della V2 sono sporchi: "DECCA", "Decca" e "Decca Records" diventano tre etichette distinte (lo stesso per artisti, generi, formati). Si uniscono dopo, in parte in automatico con MusicBrainz e in parte a mano.
- I prezzi li decide il mercato dell'usato: i circa 3.374 prezzi ancora in lire **non si convertono**, si importano vuoti e il prodotto va riprezzato quando serve.
- `stato_mb = 'da_verificare'` per tutti i prodotti migrati.

### 5.3 Sistemazione con MusicBrainz (passo 3)

1. **Abbinamento automatico** (lavoro batch): un barcode che corrisponde a **una sola** release di MusicBrainz → dati copiati, `stato_mb = 'abbinato_auto'`. Non si toccano i dati del negozio (giacenze, prezzi, prenotazioni).
2. **Revisione manuale**: più corrispondenze o nessun barcode → lista di lavoro che l'operatore smaltisce un po' alla volta (`abbinato_manuale` o `non_trovato`).

## 6. Vendita su Discogs con connessione instabile (passo 5)

Principio: **il negozio lavora sempre in locale**; Discogs viene aggiornato quando c'è connessione.

### 6.1 Copia locale degli annunci

```sql
CREATE TABLE discogs_annunci (
    id                    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    prodotto_id           BIGINT NOT NULL REFERENCES prodotti(id),
    listing_id            BIGINT UNIQUE,        -- NULL finché Discogs non l'ha creato
    discogs_release_id    BIGINT NOT NULL,
    condizione_disco      TEXT NOT NULL,
    condizione_copertina  TEXT,
    prezzo                NUMERIC(10,2) NOT NULL,
    commenti              TEXT,
    stato                 TEXT NOT NULL,        -- bozza | in_vendita | venduto | rimosso
    modificato_il         TIMESTAMPTZ NOT NULL DEFAULT now(),
    sincronizzato_il      TIMESTAMPTZ
);
```

È la "bacheca" Discogs vista dal negozio: si consulta anche senza internet.

### 6.2 Coda delle modifiche (outbox)

```sql
CREATE TABLE discogs_outbox (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    annuncio_id   BIGINT NOT NULL REFERENCES discogs_annunci(id),
    azione        TEXT NOT NULL,                -- crea | aggiorna | rimuovi
    payload       JSONB NOT NULL,
    creato_il     TIMESTAMPTZ NOT NULL DEFAULT now(),
    tentativi     INTEGER NOT NULL DEFAULT 0,
    ultimo_errore TEXT,
    inviato_il    TIMESTAMPTZ
);
```

Ogni modifica a un annuncio scrive, **nella stessa transazione**, la riga in `discogs_annunci` e quella in `discogs_outbox`. Nessuna chiamata a Discogs blocca l'operatore.

### 6.3 Sincronizzazione

Un processo del server, quando la connessione c'è:

1. **Invio**: manda in ordine le righe non inviate di `discogs_outbox`; in caso di errore riprova più tardi, senza perdere l'ordine.
2. **Ricezione**: scarica da Discogs lo stato degli annunci e gli ordini nuovi.
3. **Confronto** ("diff"): confronta lo stato remoto con `discogs_annunci` e registra le differenze. Esempio: annuncio venduto su Discogs → `stato = 'venduto'`, vendita con `canale = 'discogs'`, esistenza diminuita, evento WS ai client.
4. **Vendita in negozio di un prodotto in vendita su Discogs**: si mette in coda la rimozione dell'annuncio. Se nel frattempo è stato venduto anche online vale la regola già decisa: priorità al negozio fisico, il cliente online viene contattato per proporgli di ordinarlo.

## 7. Cosa si toglie

- `discogs_db` e il daemon `discogs-import` (con `DISCOGS_DB_URL`, `IMPORT_DATA_DIR`, `DISCOGS_IMPORT_BIN`).
- Dal gestionale: `releases` e satelliti, le vecchie `artists` e `labels`, `Mappa_Inventario`. Il server non ha ancora dati di produzione: si sostituiscono senza migrazione interna.
- La ricerca a 3 livelli diventa: `prodotti` → `musicbrainz_db` → API (facoltativo).

## 8. Ordine dei passi

| Passo | Contenuto | Internet |
| --- | --- | --- |
| 1 | Schema del §3 (anagrafiche, catalogo, negozio), API REST, migrazione dalla V2 | no |
| 2 | Client WPF con le schermate della V2 collegate al server (elenco, scheda, vendita, ricerca, stampe) e la nuova schermata Carico | no |
| 3 | `musicbrainz_db` core e autocompletamento nella scheda e nel Carico; abbinamento automatico e lista di revisione | no (solo per scaricare il dump) |
| 4 | Dettaglio opere e interpreti | no |
| 5 | Discogs: ricerca del `release_id`, copia locale degli annunci, outbox, sincronizzazione | sì, quando c'è |

## 9. Decisioni prese

- **Prezzi**: li decide il mercato dell'usato. I prezzi in lire della V2 non si convertono: si importano vuoti.
- **Aggiornamento di `musicbrainz_db`**: una volta al mese.
- **Storico vendite**: serve. Ogni Conferma è uno scontrino a sé e scala subito il magazzino. Si registrano data e ora, prodotti venduti e, se riportato, il numero dello scontrino fiscale; gli scontrini fiscali restano al registratore di cassa.
- **Giacenze semplici**: esistenza, prezzo di acquisto, prezzo di vendita, IVA.
- **Campi della V2 dal significato incerto** (Collocazione, Scorta, Cliente, Distribuzione): si tengono come legacy in `prodotti` per non perdere dati; i dubbi sono raccolti in `docs/v2-dati-da-chiarire.md` da verificare con il negozio.
- **Fornitori e distribuzione**: tenuti come legacy, non si modificano.
- **Prodotti senza barcode**: ricevono un **EAN-13 interno** con prefisso GS1 a circolazione interna (`20`), un progressivo e la cifra di controllo. Il server lo genera quando si crea un prodotto senza codice; il codice si può stampare in etichetta e leggere col lettore come gli altri.
- **`Venduti` della V2** (29.640 righe codice + quantità, senza date, di cui 1.038 con codici inesistenti): **non si migra**. La migrazione la esporta così com'è in un CSV a parte, come archivio, senza toccare il nuovo database; cosa farne si decide poi con il negozio. Lo storico vero parte da zero con la V3.
- **Carico di magazzino**: schermata dedicata con il lettore di barcode (§4.1), voce principale **Carico** nel menu accanto a Vendita. Ogni operazione finisce nel registro (§3.5).

## 10. Decisioni aperte

- **Copie e annunci**: un prodotto con esistenza > 1 può avere più annunci Discogs (copie con condizioni diverse)? Rimandato al passo 5.
