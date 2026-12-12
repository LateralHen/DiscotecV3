-- Schema del gestionale V3: catalogo relazionale + negozio.
-- Design: docs/superpowers/specs/2026-12-11-articoli-musicbrainz-discogs-design.md (§3)
--
-- Si applica a gestionale_db in aggiunta alle tabelle esistenti (audit_log compresa).
-- Le vecchie tabelle (releases, Mappa_Inventario, …) verranno tolte in un passo successivo.
-- Rilanciabile: ogni oggetto usa IF NOT EXISTS.

-- ─── Anagrafiche ──────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS etichette (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome         TEXT NOT NULL UNIQUE,
    mb_label_id  UUID
);

CREATE TABLE IF NOT EXISTS artisti (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome          TEXT NOT NULL,
    tipo          TEXT,                 -- persona | gruppo | orchestra | coro | …
    mb_artist_id  UUID
);
CREATE INDEX IF NOT EXISTS idx_artisti_nome ON artisti (nome);

CREATE TABLE IF NOT EXISTS generi (
    id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome  TEXT NOT NULL UNIQUE
);

CREATE TABLE IF NOT EXISTS formati (
    id    BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nome  TEXT NOT NULL UNIQUE
);

-- Legacy: copia della tabella Fornitori della V2, non collegata a niente.
CREATE TABLE IF NOT EXISTS fornitori (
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

-- ─── Catalogo ─────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS prodotti (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    codice              TEXT NOT NULL UNIQUE,   -- EAN come testo, 13 cifre
    titolo              TEXT,
    etichetta_id        BIGINT REFERENCES etichette(id),
    sigla               TEXT,                   -- numero di catalogo
    formato_id          BIGINT REFERENCES formati(id),
    quantita_supporti   INTEGER NOT NULL DEFAULT 1,
    genere_id           BIGINT REFERENCES generi(id),
    data_disco          TEXT,                   -- testo libero come nella V2 (campo DataFC)
    data_uscita         TEXT,
    -- Campi legacy della V2: si conservano per non perdere dati, significato da chiarire
    -- (docs/v2-dati-da-chiarire.md). Si potranno correggere o togliere in seguito.
    distribuzione       TEXT,
    collocazione        TEXT,
    scorta              INTEGER,
    segno_cliente       TEXT,                   -- campo "Cliente" della V2: sigle (DSG, *, VE…), non nomi
    mb_release_id       UUID,                   -- da dove sono stati copiati i dati; nessuna FK
    discogs_release_id  BIGINT,                 -- per vendere su Discogs; nessuna FK
    stato_mb            TEXT NOT NULL DEFAULT 'da_verificare'
                        CHECK (stato_mb IN ('da_verificare', 'abbinato_auto', 'abbinato_manuale', 'non_trovato')),
    creato_il           TIMESTAMPTZ NOT NULL DEFAULT now(),
    aggiornato_il       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_prodotti_etichetta_sigla ON prodotti (etichetta_id, sigla);
CREATE INDEX IF NOT EXISTS idx_prodotti_sigla           ON prodotti (sigla);
CREATE INDEX IF NOT EXISTS idx_prodotti_stato_mb        ON prodotti (stato_mb) WHERE stato_mb <> 'abbinato_manuale';

CREATE TABLE IF NOT EXISTS prodotto_artisti (
    prodotto_id  BIGINT  NOT NULL REFERENCES prodotti(id) ON DELETE CASCADE,
    artista_id   BIGINT  NOT NULL REFERENCES artisti(id),
    ruolo        TEXT    NOT NULL,   -- autore | esecutore | compositore | direttore | orchestra | solista | …
    posizione    INTEGER NOT NULL DEFAULT 1,
    PRIMARY KEY (prodotto_id, artista_id, ruolo)
);
CREATE INDEX IF NOT EXISTS idx_prodotto_artisti_artista ON prodotto_artisti (artista_id);

-- Progressivo per i codici EAN-13 interni (prefisso 20) dei prodotti senza barcode.
CREATE SEQUENCE IF NOT EXISTS seq_ean_interno START 1;

-- ─── Negozio ──────────────────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS giacenze (
    prodotto_id      BIGINT PRIMARY KEY REFERENCES prodotti(id) ON DELETE CASCADE,
    esistenza        INTEGER NOT NULL DEFAULT 0,
    prezzo_acquisto  NUMERIC(10,2),     -- "PrezzoListino" della V2
    prezzo_vendita   NUMERIC(10,2),
    iva              INTEGER,
    aggiornato_il    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS prenotazioni (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    prodotto_id  BIGINT NOT NULL REFERENCES prodotti(id) ON DELETE CASCADE,
    cliente      TEXT NOT NULL,
    data         DATE NOT NULL DEFAULT current_date,
    note         TEXT
);
CREATE INDEX IF NOT EXISTS idx_prenotazioni_prodotto ON prenotazioni (prodotto_id);

CREATE TABLE IF NOT EXISTS vendite (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    data_ora       TIMESTAMPTZ NOT NULL DEFAULT now(),
    rif_scontrino  TEXT,                                  -- facoltativo
    canale         TEXT NOT NULL DEFAULT 'negozio'
                   CHECK (canale IN ('negozio', 'discogs'))
);
CREATE INDEX IF NOT EXISTS idx_vendite_data ON vendite (data_ora);

CREATE TABLE IF NOT EXISTS vendita_righe (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    vendita_id       BIGINT NOT NULL REFERENCES vendite(id) ON DELETE CASCADE,
    prodotto_id      BIGINT NOT NULL REFERENCES prodotti(id),
    quantita         INTEGER NOT NULL CHECK (quantita <> 0),   -- negativa = reso
    prezzo_unitario  NUMERIC(10,2),                            -- copiato al momento della vendita
    iva              INTEGER
);
CREATE INDEX IF NOT EXISTS idx_vendita_righe_vendita  ON vendita_righe (vendita_id);
CREATE INDEX IF NOT EXISTS idx_vendita_righe_prodotto ON vendita_righe (prodotto_id);
