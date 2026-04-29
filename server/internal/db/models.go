package db

import "time"

type Artist struct {
	ArtistID    int64   `json:"artist_id"`
	Name        string  `json:"name"`
	Realname    *string `json:"realname"`
	Profile     *string `json:"profile"`
	DataQuality *string `json:"data_quality"`
}

type Label struct {
	LabelID     int64   `json:"label_id"`
	Name        string  `json:"name"`
	Contactinfo *string `json:"contactinfo"`
	Profile     *string `json:"profile"`
	DataQuality *string `json:"data_quality"`
}

type Release struct {
	ReleaseID           int64      `json:"release_id"`
	MasterID            *int64     `json:"master_id"`
	MasterIsMainRelease *bool      `json:"master_is_main_release"`
	Title               string     `json:"title"`
	Country             *string    `json:"country"`
	ReleasedRaw         *string    `json:"released_raw"`
	ReleasedDate        *time.Time `json:"released_date"`
	Notes               *string    `json:"notes"`
	DataQuality         *string    `json:"data_quality"`
}

type ReleaseArtistCredit struct {
	ReleaseID  int64   `json:"release_id"`
	ArtistID   *int64  `json:"artist_id"`
	ArtistName string  `json:"artist_name"`
	Anv        *string `json:"anv"`
	JoinPhrase *string `json:"join_phrase"`
	SeqNo      int     `json:"seq_no"`
}

type ReleaseGenre struct {
	ReleaseID int64  `json:"release_id"`
	Genre     string `json:"genre"`
	SeqNo     int    `json:"seq_no"`
}

type ReleaseStyle struct {
	ReleaseID int64  `json:"release_id"`
	Style     string `json:"style"`
	SeqNo     int    `json:"seq_no"`
}

type ReleaseLabel struct {
	ReleaseID int64   `json:"release_id"`
	LabelID   *int64  `json:"label_id"`
	LabelName string  `json:"label_name"`
	Catno     *string `json:"catno"`
	SeqNo     int     `json:"seq_no"`
}

type ReleaseFormat struct {
	ReleaseFormatID int64   `json:"release_format_id"`
	ReleaseID       int64   `json:"release_id"`
	Name            string  `json:"name"`
	Qty             *int    `json:"qty"`
	TextDesc        *string `json:"text_desc"`
	SeqNo           int     `json:"seq_no"`
}

type ReleaseIdentifier struct {
	ReleaseID      int64   `json:"release_id"`
	IdentifierType string  `json:"identifier_type"`
	Description    *string `json:"description"`
	Value          string  `json:"value"`
	SeqNo          int     `json:"seq_no"`
}

type Track struct {
	TrackID       int64   `json:"track_id"`
	ReleaseID     int64   `json:"release_id"`
	ParentTrackID *int64  `json:"parent_track_id"`
	PositionRaw   *string `json:"position_raw"`
	Title         string  `json:"title"`
	DurationRaw   *string `json:"duration_raw"`
	TrackType     *string `json:"track_type"`
	SeqNo         int     `json:"seq_no"`
}

// ReleaseCompleto aggrega Release con tutte le sue tabelle satellite.
type ReleaseCompleto struct {
	Release
	Artists     []ReleaseArtistCredit `json:"artists"`
	Genres      []ReleaseGenre        `json:"genres"`
	Styles      []ReleaseStyle        `json:"styles"`
	Labels      []ReleaseLabel        `json:"labels"`
	Formats     []ReleaseFormat       `json:"formats"`
	Identifiers []ReleaseIdentifier   `json:"identifiers"`
	Tracks      []Track               `json:"tracks"`
}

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

type ListReleaseFiltro struct {
	Title   string
	Country string
	Limit   int
	Offset  int
}

type InventarioFiltro struct {
	Cliente         string
	ReleaseID       *int64
	SoloDisponibili bool
	Limit           int
	Offset          int
}
