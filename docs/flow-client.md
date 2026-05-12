# Flussi di Lavoro: Lato Client

Questo documento descrive le principali operazioni effettuate dagli operatori tramite il client.

> **Nota Bene:** Tutti i flussi descritti di seguito partono sempre dalla **Homepage** principale, che si presenta con un'interfaccia molto semplice ed essenziale.

---

## 1. Vendita Prodotto

Questo flusso descrive i passaggi per avviare la vendita di un articolo tramite lettura o inserimento del codice a barre.

### 1.1. Diagramma di Sequenza


```mermaid
sequenceDiagram
    autonumber
    actor Operatore
    participant UI as Interfaccia (Client)
    participant Sistema as Backend/DB
    
    Operatore->>UI: Dalla Homepage, clicca su "Vendita"
    UI-->>Operatore: Apre la schermata di Vendita
    Operatore->>UI: Inserisce il Codice a Barre
    Note over UI: Azione automatica:<br/>Nessun tasto di conferma richiesto
    UI->>Sistema: Invia query di ricerca per il prodotto
    Sistema-->>UI: Restituisce dati (Prezzo, Copie in negozio, ecc.)
    UI-->>Operatore: Popola la schermata con i risultati
```

## 2. Ricerca Prodotti

Questo flusso permette all'operatore di consultare il catalogo attraverso una ricerca testuale o per filtri, passando per una panoramica generale prima di arrivare al dettaglio.

### 2.1. Diagramma di Sequenza


```mermaid
sequenceDiagram
    autonumber
    actor Operatore
    participant UI as Interfaccia (Client)
    participant Sistema as Backend/DB
    
    Operatore->>UI: Dalla Homepage, clicca su "Ricerca"
    UI-->>Operatore: Mostra barra di ricerca
    Operatore->>UI: Inserisce termini (Titolo, Autore, etc.)
    UI->>Sistema: Query di ricerca
    Sistema-->>UI: Restituisce lista risultati
    UI-->>Operatore: Visualizza Risultati in **Vista Tabellare**
    
    Note over Operatore, UI: L'operatore individua il prodotto corretto
    
    Operatore->>UI: Clicca sulla riga del prodotto scelto
    UI-->>Operatore: Apre **Scheda Dettaglio** con info complete
```

### 2.2. Tabella del Flusso

|**Fase**|**Descrizione**|**Output Visivo**|
|---|---|---|
|**Ricerca**|L'operatore inserisce i metadati (es. Titolo, Artista o Genere).|Input field attivo|
|**Preview**|Il sistema mostra tutti i match in una **griglia tabellare**.|Tabella con dati essenziali|
|**Selezione**|L'operatore seleziona la riga specifica per approfondire.|Highlighting riga|
|**Dettaglio**|Si apre la vista completa con stock, prezzi e note tecniche.|Scheda prodotto completa|

### 2.3. Dettagli della Vista Tabellare

Per garantire velocità all'operatore, la tabella mostra solo le colonne indispensabili per l'identificazione rapida.

Ricevuto. Trattandosi di una parte cruciale, iniziamo con una bozza solida che copre la logica standard di carico merce. Successivamente potremo integrare i dettagli specifici sulle logiche di business (come il ricarico dei prezzi, la gestione dei fornitori o la creazione di nuove schede prodotto).

## 3. Inserimenti in Magazzino

Questo flusso gestisce l'ingresso di nuova merce a sistema, permettendo di aggiornare le quantità esistenti o di inserire nuovi prodotti nel database tramite una ricerca a cascata.

### 3.1. Diagramma di Sequenza


```mermaid
sequenceDiagram
    autonumber
    actor Operatore
    participant UI as Interfaccia (Client)
    participant S as Backend (Server)
    participant Local as discotec_db
    participant Offline as discogs_db (Offline)
    participant API as Discogs API (Online)

    Operatore->>UI: Inserisce/Scansiona Barcode
    UI->>S: Avvia ricerca prodotto
    
    rect rgb(240, 240, 240)
    Note over S, Local: Livello 1: Database Locale
    S->>Local: Query Prodotto
    Local-->>S: Risultato (Presente/Assente)
    end

    alt Non trovato in discotec_db
        rect rgb(220, 235, 255)
        Note over S, Offline: Livello 2: Dump Discogs Locale
        S->>Offline: Query Dati Estesi
        Offline-->>S: Risultato (Presente/Assente)
        end
        
        alt Non trovato in discogs_db
            rect rgb(210, 255, 210)
            Note over S, API: Livello 3: Sorgente Esterna
            S->>API: Richiesta via Web API
            API-->>S: Risultato (Dati Prodotto/404)
            end
        end
    end

    S-->>UI: Restituisce il miglior match trovato
    
    alt Successo (Trovato in uno dei 3 livelli)
        UI-->>Operatore: Mostra scheda precompilata
        Operatore->>UI: Conferma quantità e prezzo
        UI->>S: Salva in discotec_db
    else Fallimento Totale
        UI-->>Operatore: Notifica "Prodotto non trovato"
        UI-->>Operatore: Abilita inserimento manuale da zero
    end
```

### 3.2. Tabella del Flusso

| **Passo** | **Azione**          | **Descrizione**                                                                |
| --------- | ------------------- | ------------------------------------------------------------------------------ |
| **1**     | **Identificazione** | Scansione del Barcode per verificare se l'articolo è già a catalogo.           |
| **2**     | **Verifica Stato**  | Se il prodotto esiste, vengono mostrati i dati correnti per evitare duplicati. |
| **3**     | **Input Dati**      | L'operatore inserisce il numero di unità fisiche arrivate.                     |
| **4**     | **Validazione**     | Controllo e eventuale aggiornamento del prezzo di vendita rispetto al carico.  |
| **5**     | **Chiusura**        | Il sistema aggiorna le giacenze e logga l'operazione di carico.                |

### 3.3. Dettaglio dei Livelli di Ricerca

Quando il barcode è presente, il sistema interroga le sorgenti in questo ordine rigoroso:

1. **Livello 1: `discotec_db` (Locale)**: Cerca nel database storico del negozio. Se esiste, il prodotto è già stato gestito in passato.
    
2. **Livello 2: `discogs_db` (Offline Dump)**: Se non è in locale, interroga il database offline di Discogs per recuperare i metadati tecnici (artista, titolo, label).
    
3. Livello 3: **Discogs API (Online)**: Ultima risorsa; interroga i server di Discogs via web per novità o prodotti non presenti nel dump locale.
    

### 3.4. Gestione Caso Limite: Assenza di Barcode

Se l'articolo è sprovvisto di codice a barre (es. usato d'epoca o edizioni speciali):

- **Generazione Identificativo**: Il sistema genera un codice **EAN-13** univoco.
    
- **Standard Interno**: Il codice segue la struttura EAN ma utilizza un **prefisso dedicato** all'uso interno per evitare conflitti con prodotti commerciali futuri.
    
- **Check Digit**: Il sistema calcola automaticamente la tredicesima cifra di controllo per garantire la compatibilità con gli scanner.
    

### 3.5. Fase Finale: Il Carico

Una volta che il prodotto è stato identificato (o creato):

1. L'operatore visualizza i dati precompilati nella maschera.
    
2. Inserisce il **numero di copie** in arrivo.
    
3. Verifica o modifica il **prezzo di vendita**.
    
4. Conferma l'operazione: il sistema aggiorna le giacenze in `discotec_db` e riporta l'utente alla **Homepage**.
    

## 4. Modifica Scheda Prodotto

Questo flusso permette di correggere errori di inserimento o aggiornare i metadati di un articolo già presente nel database locale.

### 4.1. Diagramma di Sequenza


``` mermaid
sequenceDiagram
    autonumber
    actor Operatore
    participant UI as Interfaccia (Client)
    participant S as Backend (Server)

    Operatore->>UI: Individua il prodotto (via Ricerca o Carico)
    Operatore->>UI: Clicca su "Modifica" (o abilita i campi)
    UI-->>Operatore: Rende i campi editabili
    Operatore->>UI: Modifica i valori (es. Prezzo, Titolo, Note)
    Operatore->>UI: Clicca su "Salva Modifiche"
    UI->>S: Invia pacchetto Update a discotec_db
    S-->>UI: Conferma aggiornamento avvenuto
    UI-->>Operatore: Notifica di successo e torna in modalità sola lettura
```

### 4.2. Tabella del Flusso

|**Passo**|**Azione**|**Risultato**|
|---|---|---|
|**1**|**Accesso**|L'operatore seleziona un prodotto esistente dalla tabella dei risultati.|
|**2**|**Editing**|I campi di testo e i selettori diventano attivi per la modifica.|
|**3**|**Update**|Vengono variati i dati necessari (es. correzione di un refuso nel titolo).|
|**4**|**Salvataggio**|Il client invia solo i campi modificati (o l'intero oggetto) al database locale.|

### 4.3. Note sul Comportamento

- **Integrità del Barcode**: Se l'operatore modifica il codice a barre di un prodotto esistente, il sistema effettua un controllo per evitare la creazione di duplicati accidentali in `discotec_db`.
    
- **Sincronizzazione**: Ogni modifica effettuata qui ha effetto immediato sulla visibilità del prodotto sia nel flusso di **Vendita** che in quello di **Ricerca**.
