// Package db — modelli Go che rispecchiano le tabelle PostgreSQL di DiscotecV3.
// Regole di mappatura:
//   - BIGINT  → int64
//   - INTEGER → int
//   - TEXT nullable → *string
//   - BIGINT nullable → *int64
//   - INTEGER nullable → *int
//   - NUMERIC(10,2) → *float64  (precisione sufficiente per prezzi di dischi)
//   - DATE nullable → *time.Time (pgx scansiona DATE in time.Time)
package db

import "time"

// ─── Anagrafiche ──────────────────────────────────────────────────────────────

// Artista rappresenta una riga di Anagrafica_Artisti.
type Artista struct {
	ArtistID  int64   `json:"artist_id"`
	Nome      *string `json:"nome"`
	NomeReale *string `json:"nome_reale"`
	Profilo   *string `json:"profilo"`
}

// Etichetta rappresenta una riga di Anagrafica_Etichette.
type Etichetta struct {
	LabelID      int64   `json:"label_id"`
	Nome         *string `json:"nome"`
	InfoContatto *string `json:"info_contatto"`
	Profilo      *string `json:"profilo"`
}

// ─── Album (tabella centrale) ─────────────────────────────────────────────────

// AlbumDettagli rappresenta una riga di Album_Dettagli.
type AlbumDettagli struct {
	ReleaseID  int64   `json:"release_id"`
	MasterID   *int64  `json:"master_id"`
	Titolo     string  `json:"titolo"`
	Paese      *string `json:"paese"`
	DataUscita *string `json:"data_uscita"` // formato variabile Discogs: "2024", "2024-06", "2024-06-21"
	Note       *string `json:"note"`
}

// ─── Tabelle satellite di Album ───────────────────────────────────────────────

// AlbumGenere rappresenta una riga di Album_Generi.
type AlbumGenere struct {
	ReleaseID int64  `json:"release_id"`
	Genere    string `json:"genere"`
	SeqNo     int    `json:"seq_no"`
}

// AlbumStile rappresenta una riga di Album_Stili.
type AlbumStile struct {
	ReleaseID int64  `json:"release_id"`
	Stile     string `json:"stile"`
	SeqNo     int    `json:"seq_no"`
}

// AlbumSupporto rappresenta una riga di Album_Supporti.
// SupportoID è generato dal DB; lasciarlo 0 in fase di inserimento.
type AlbumSupporto struct {
	SupportoID int64   `json:"supporto_id"`
	ReleaseID  int64   `json:"release_id"`
	Formato    *string `json:"formato"`
	Qta        *int    `json:"qta"`
	DescExtra  *string `json:"desc_extra"`
}

// AlbumCodice rappresenta una riga di Album_Codici.
type AlbumCodice struct {
	ReleaseID int64  `json:"release_id"`
	Tipo      string `json:"tipo"`   // es. "Barcode", "Matrix / Runout"
	Valore    string `json:"valore"`
}

// AlbumEtichetta rappresenta una riga di Album_Etichette.
// Nota: diversa da Anagrafica_Etichette — è la relazione release↔etichetta.
type AlbumEtichetta struct {
	ReleaseID int64  `json:"release_id"`
	LabelName string `json:"label_name"`
	CatNo     string `json:"catno"`
}

// AlbumTraccia rappresenta una riga di Album_Tracce.
// TrackID è generato dal DB; lasciarlo 0 in fase di inserimento.
type AlbumTraccia struct {
	TrackID   int64   `json:"track_id"`
	ReleaseID int64   `json:"release_id"`
	Posizione *string `json:"posizione"` // es. "A1", "B2"
	Titolo    *string `json:"titolo"`
	Durata    *string `json:"durata"` // es. "3:45"
	SeqNo     *int    `json:"seq_no"`
}

// LinkAlbumArtista rappresenta una riga di Link_Album_Artisti.
type LinkAlbumArtista struct {
	ReleaseID  int64   `json:"release_id"`
	ArtistID   int64   `json:"artist_id"`
	ArtistName *string `json:"artist_name"` // nome denormalizzato
	JoinPhrase *string `json:"join_phrase"` // es. " & ", " feat. "
	SeqNo      int     `json:"seq_no"`
}

// ─── Vista aggregata ──────────────────────────────────────────────────────────

// AlbumCompleto aggrega Album_Dettagli con tutte le sue tabelle satellite.
// È la struct scambiata con il frontend per visualizzazione e caricamento da Discogs.
// Le slice sono sempre inizializzate (mai nil) → il JSON emette [] invece di null.
type AlbumCompleto struct {
	AlbumDettagli
	Artisti   []LinkAlbumArtista `json:"artisti"`
	Generi    []AlbumGenere      `json:"generi"`
	Stili     []AlbumStile       `json:"stili"`
	Supporti  []AlbumSupporto    `json:"supporti"`
	Etichette []AlbumEtichetta   `json:"etichette"`
	Codici    []AlbumCodice      `json:"codici"`
	Tracce    []AlbumTraccia     `json:"tracce"`
}

// ─── Inventario ───────────────────────────────────────────────────────────────

// VoceInventario rappresenta una riga di Mappa_Inventario.
type VoceInventario struct {
	TmpID           int64      `json:"tmp_id"`
	ReleaseID       *int64     `json:"release_id"`
	PrezzoAcquisto  *float64   `json:"prezzo_acquisto"`
	IVA             *int       `json:"iva"`
	PrezzoVendita   *float64   `json:"prezzo_vendita"`
	Giacenza        int        `json:"giacenza"`
	DataCarico      *time.Time `json:"data_carico"`
	PrenotatoDa     *string    `json:"prenotato_da"`
	LegacyAutore    *string    `json:"legacy_autore"`
	LegacyEsecutore *string    `json:"legacy_esecutore"`
	LegacyGenere    *string    `json:"legacy_genere"`
	Distribuzione   *string    `json:"distribuzione"`
}

// ─── Parametri di filtro ──────────────────────────────────────────────────────

// ListAlbumFiltro contiene i parametri opzionali per ListAlbum.
// I campi stringa vuoti vengono ignorati.
type ListAlbumFiltro struct {
	Titolo string // ricerca ILIKE, case-insensitive
	Paese  string
	Limit  int // 0 = nessun limite
	Offset int
}

// InventarioFiltro contiene i parametri opzionali per ListInventario.
type InventarioFiltro struct {
	Cliente        string // ricerca ILIKE sul nome cliente
	ReleaseID      *int64 // filtra per release specifica
	SoloDisponibili bool   // WHERE giacenza > 0
	Limit          int    // 0 = nessun limite
	Offset         int
}
