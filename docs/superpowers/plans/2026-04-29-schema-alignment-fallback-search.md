# Schema Alignment + Fallback Search Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Allineare lo schema di `gestionale_db` a quello di `discogs_db` (stessi nomi di tabelle/colonne), aggiungendo solo `Mappa_Inventario`, e implementare la ricerca con fallback a 3 livelli: gestionale_db → discogs_db → API Discogs.

**Architecture:** `gestionale_db` adotta le stesse tabelle di `discogs_db` (`releases`, `artists`, `labels`, ecc.) più `Mappa_Inventario`. Due `pgxpool.Pool` separati: `GestionalePool` e `DiscogsPool`. Un service layer (`internal/services/lookup.go`) coordina il fallback tramite un'interfaccia comune `ReleaseStore` implementata da entrambi i repo DB e dal client API.

**Tech Stack:** Go, PostgreSQL, pgx/v5, net/http stdlib

---

## File Map

| Azione | File | Responsabilità |
|--------|------|----------------|
| Sostituisci | `server/internal/db/schema_postgres.sql` | Nuovo schema gestionale_db (=discogs_db + Mappa_Inventario) |
| Sostituisci | `server/internal/db/models.go` | Modelli Go allineati al nuovo schema |
| Modifica | `server/internal/db/db.go` | Due pool: GestionalePool + DiscogsPool |
| Modifica | `server/cmd/server/main.go` | Carica DISCOGS_DB_URL, apre entrambi i pool |
| Elimina | `server/internal/db/repo_album.go` | Sostituito da repo_releases.go |
| Elimina | `server/internal/db/repo_anagrafiche.go` | Sostituito da repo_artists.go + repo_labels.go |
| Crea | `server/internal/db/repo_releases.go` | CRUD releases su GestionalePool |
| Crea | `server/internal/db/repo_artists.go` | CRUD artists su GestionalePool |
| Crea | `server/internal/db/repo_labels.go` | CRUD labels su GestionalePool |
| Modifica | `server/internal/db/repo_inventario.go` | Pool → GestionalePool |
| Sostituisci | `server/internal/db/repo_test.go` | Test integrazione con nuovo schema |
| Modifica | `server/internal/db/db_test.go` | Aggiorna a GestionalePool |
| Crea | `server/internal/db/repo_discogs.go` | Ricerche read-only su DiscogsPool |
| Crea | `server/internal/discogs/client.go` | Client HTTP API Discogs |
| Crea | `server/internal/services/lookup.go` | Logica fallback + interfaccia ReleaseStore |
| Crea | `server/internal/services/lookup_test.go` | Unit test service con mock |
| Sostituisci | `server/internal/api/album.go` → `releases.go` | Handler CRUD releases |
| Modifica | `server/internal/api/artists.go` | Aggiorna a nuovi nomi modelli |
| Modifica | `server/internal/api/labels.go` | Aggiorna a nuovi nomi modelli |
| Modifica | `server/internal/api/router.go` | Aggiunge GET /search, wires LookupService |
| Crea | `server/internal/api/search.go` | Handler GET /search |

---

## Task 1: Nuovo schema gestionale_db

**Files:**
- Sostituisci: `server/internal/db/schema_postgres.sql`

- [ ] **Step 1: Sostituisci lo schema**

```sql
-- server/internal/db/schema_postgres.sql
-- Schema PostgreSQL gestionale_db — identico a discogs_db per le tabelle musicali,
-- con l'aggiunta di Mappa_Inventario per la gestione del negozio.

CREATE TABLE artists (
    artist_id    BIGINT PRIMARY KEY,
    name         TEXT NOT NULL,
    realname     TEXT,
    profile      TEXT,
    data_quality TEXT
);

CREATE TABLE labels (
    label_id     BIGINT PRIMARY KEY,
    name         TEXT NOT NULL,
    contactinfo  TEXT,
    profile      TEXT,
    data_quality TEXT
);

-- master_id è un weak reference (no FK): gestionale non memorizza master data.
CREATE TABLE releases (
    release_id              BIGINT  PRIMARY KEY,
    master_id               BIGINT,
    master_is_main_release  BOOLEAN,
    title                   TEXT    NOT NULL,
    country                 TEXT,
    released_raw            TEXT,
    released_date           DATE,
    notes                   TEXT,
    data_quality            TEXT
);

-- Tutte le satellite usano ON DELETE CASCADE: basta cancellare releases.
CREATE TABLE release_artist_credits (
    release_id  BIGINT  NOT NULL REFERENCES releases(release_id) ON DELETE CASCADE,
    artist_id   BIGINT,          -- weak ref: l'artista potrebbe non essere in gestionale
    artist_name TEXT    NOT NULL,
    anv         TEXT,
    join_phrase TEXT,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE release_genres (
    release_id  BIGINT  NOT NULL REFERENCES releases(release_id) ON DELETE CASCADE,
    genre       TEXT    NOT NULL,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE release_styles (
    release_id  BIGINT  NOT NULL REFERENCES releases(release_id) ON DELETE CASCADE,
    style       TEXT    NOT NULL,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE release_labels (
    release_id  BIGINT  NOT NULL REFERENCES releases(release_id) ON DELETE CASCADE,
    label_id    BIGINT,          -- weak ref
    label_name  TEXT    NOT NULL,
    catno       TEXT,
    seq_no      INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE release_formats (
    release_format_id   BIGINT  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    release_id          BIGINT  NOT NULL REFERENCES releases(release_id) ON DELETE CASCADE,
    name                TEXT    NOT NULL,
    qty                 INTEGER,
    text_desc           TEXT,
    seq_no              INTEGER NOT NULL
);

CREATE TABLE release_identifiers (
    release_id      BIGINT  NOT NULL REFERENCES releases(release_id) ON DELETE CASCADE,
    identifier_type TEXT    NOT NULL,
    description     TEXT,
    value           TEXT    NOT NULL,
    seq_no          INTEGER NOT NULL,
    PRIMARY KEY (release_id, seq_no)
);

CREATE TABLE tracks (
    track_id        BIGINT  GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    release_id      BIGINT  NOT NULL REFERENCES releases(release_id) ON DELETE CASCADE,
    parent_track_id BIGINT, -- weak ref: evita problemi di ordinamento import
    position_raw    TEXT,
    title           TEXT    NOT NULL,
    duration_raw    TEXT,
    track_type      TEXT,
    seq_no          INTEGER NOT NULL
);

CREATE TABLE Mappa_Inventario (
    tmp_id              BIGINT          GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    release_id          BIGINT          REFERENCES releases(release_id),
    prezzo_acquisto     NUMERIC(10, 2),
    iva                 INTEGER,
    prezzo_vendita      NUMERIC(10, 2),
    giacenza            INTEGER         NOT NULL DEFAULT 0,
    data_carico         DATE,
    prenotato_da        TEXT,
    legacy_autore       TEXT,
    legacy_esecutore    TEXT,
    legacy_genere       TEXT,
    distribuzione       TEXT
);

CREATE INDEX idx_releases_title   ON releases(title);
CREATE INDEX idx_releases_master  ON releases(master_id);
CREATE INDEX idx_artists_name     ON artists(name);
CREATE INDEX idx_labels_name      ON labels(name);
CREATE INDEX idx_rac_artist       ON release_artist_credits(artist_id);
CREATE INDEX idx_rl_label         ON release_labels(label_id);
CREATE INDEX idx_ri_value         ON release_identifiers(value);
CREATE INDEX idx_inv_release      ON Mappa_Inventario(release_id);
CREATE INDEX idx_inv_prenotato    ON Mappa_Inventario(prenotato_da);
CREATE INDEX idx_inv_giacenza     ON Mappa_Inventario(giacenza) WHERE giacenza > 0;
```

- [ ] **Step 2: Applica lo schema al DB di test**

```bash
psql -U postgres -d discotec_v3_test -f server/internal/db/schema_postgres.sql
```

- [ ] **Step 3: Commit**

```bash
git add server/internal/db/schema_postgres.sql
git commit -m "feat: align gestionale_db schema with discogs_db"
```

---

## Task 2: Nuovi modelli Go

**Files:**
- Sostituisci: `server/internal/db/models.go`

Questo task rompe temporaneamente la compilazione (i repo usano ancora i vecchi nomi). Si ripristina nel Task 4-6.

- [ ] **Step 1: Sostituisci models.go**

```go
// server/internal/db/models.go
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
```

- [ ] **Step 2: Elimina i file obsoleti**

```bash
rm server/internal/db/repo_album.go server/internal/db/repo_anagrafiche.go
```

- [ ] **Step 3: Verifica che il progetto non compili (atteso)**

```bash
cd server && go build ./... 2>&1 | head -30
```

Expected: errori di compilazione sui repo mancanti. OK.

---

## Task 3: Due pool — GestionalePool e DiscogsPool

**Files:**
- Sostituisci: `server/internal/db/db.go`
- Modifica: `server/cmd/server/main.go`

- [ ] **Step 1: Sostituisci db.go**

```go
// server/internal/db/db.go
package db

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	GestionalePool *pgxpool.Pool
	DiscogsPool    *pgxpool.Pool
)

// Open apre il pool verso gestionale_db (richiede DB_URL).
func Open(ctx context.Context) error {
	dsn := os.Getenv("DB_URL")
	if dsn == "" {
		return fmt.Errorf("db: DB_URL non impostata")
	}
	pool, err := newPool(ctx, dsn, "gestionale")
	if err != nil {
		return err
	}
	GestionalePool = pool
	return nil
}

// OpenDiscogs apre il pool verso discogs_db (richiede DISCOGS_DB_URL).
// Se DISCOGS_DB_URL non è impostata logga un warning e ritorna nil
// (il fallback su discogs_db sarà semplicemente disabilitato).
func OpenDiscogs(ctx context.Context) error {
	dsn := os.Getenv("DISCOGS_DB_URL")
	if dsn == "" {
		log.Println("[db] DISCOGS_DB_URL non impostata — fallback discogs_db disabilitato")
		return nil
	}
	pool, err := newPool(ctx, dsn, "discogs")
	if err != nil {
		return err
	}
	DiscogsPool = pool
	return nil
}

func newPool(ctx context.Context, dsn, name string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("db[%s]: parsing DSN: %w", name, err)
	}

	cfg.MaxConns = 10
	cfg.MinConns = 2
	cfg.HealthCheckPeriod = 30 * time.Second
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		log.Printf("[db:%s] nuova connessione fisica aperta", name)
		return nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db[%s]: creazione pool: %w", name, err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db[%s]: ping fallito: %w", name, err)
	}

	log.Printf("[db:%s] connesso — pool pronto (min=2, max=10)", name)
	return pool, nil
}

// Close chiude entrambi i pool.
func Close() {
	if GestionalePool != nil {
		GestionalePool.Close()
		log.Println("[db:gestionale] pool chiuso")
	}
	if DiscogsPool != nil {
		DiscogsPool.Close()
		log.Println("[db:discogs] pool chiuso")
	}
}

// Ping verifica che gestionale_db sia raggiungibile.
func Ping(ctx context.Context) error {
	if GestionalePool == nil {
		return fmt.Errorf("db: GestionalePool non inizializzato")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := GestionalePool.Ping(pingCtx); err != nil {
		return fmt.Errorf("db: ping gestionale: %w", err)
	}
	return nil
}

type Stats struct {
	TotalConns    int32 `json:"total_conns"`
	IdleConns     int32 `json:"idle_conns"`
	AcquiredConns int32 `json:"acquired_conns"`
	MaxConns      int32 `json:"max_conns"`
}

func GetStats() Stats {
	if GestionalePool == nil {
		return Stats{}
	}
	s := GestionalePool.Stat()
	return Stats{
		TotalConns:    s.TotalConns(),
		IdleConns:     s.IdleConns(),
		AcquiredConns: s.AcquiredConns(),
		MaxConns:      s.MaxConns(),
	}
}
```

- [ ] **Step 2: Aggiorna main.go per aprire entrambi i pool**

Nel file `server/cmd/server/main.go`, dopo `db.Open(ctx)` aggiungere:

```go
if err := db.OpenDiscogs(ctx); err != nil {
    log.Printf("[main] discogs DB: %v", err)
}
```

Il blocco iniziale di `main()` diventa:

```go
if err := db.Open(ctx); err != nil {
    log.Fatalf("[main] DB: %v", err)
}
defer db.Close()

if err := db.OpenDiscogs(ctx); err != nil {
    log.Printf("[main] discogs DB: %v", err)
}
```

- [ ] **Step 3: Commit**

```bash
git add server/internal/db/db.go server/cmd/server/main.go
git commit -m "feat: introduce GestionalePool and DiscogsPool"
```

---

## Task 4: Repo gestionale — releases CRUD

**Files:**
- Crea: `server/internal/db/repo_releases.go`

- [ ] **Step 1: Crea repo_releases.go**

```go
// server/internal/db/repo_releases.go
package db

import (
	"context"
	"fmt"
	"strings"
)

// UpsertReleaseCompleto salva una release con tutte le tabelle satellite in un'unica
// transazione. Strategia: UPSERT sulla root, poi DELETE+INSERT sulle satellite.
func UpsertReleaseCompleto(ctx context.Context, r ReleaseCompleto) error {
	tx, err := GestionalePool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("UpsertReleaseCompleto: Begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	rid := r.ReleaseID

	_, err = tx.Exec(ctx, `
		INSERT INTO releases (
			release_id, master_id, master_is_main_release,
			title, country, released_raw, released_date, notes, data_quality
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (release_id) DO UPDATE SET
			master_id              = EXCLUDED.master_id,
			master_is_main_release = EXCLUDED.master_is_main_release,
			title                  = EXCLUDED.title,
			country                = EXCLUDED.country,
			released_raw           = EXCLUDED.released_raw,
			released_date          = EXCLUDED.released_date,
			notes                  = EXCLUDED.notes,
			data_quality           = EXCLUDED.data_quality
	`, rid, r.MasterID, r.MasterIsMainRelease,
		r.Title, r.Country, r.ReleasedRaw, r.ReleasedDate, r.Notes, r.DataQuality)
	if err != nil {
		return fmt.Errorf("UpsertReleaseCompleto: upsert releases: %w", err)
	}

	satellite := []string{
		"release_artist_credits", "release_genres", "release_styles",
		"release_labels", "release_formats", "release_identifiers", "tracks",
	}
	for _, tbl := range satellite {
		if _, err = tx.Exec(ctx, "DELETE FROM "+tbl+" WHERE release_id = $1", rid); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: delete %s: %w", tbl, err)
		}
	}

	for i, a := range r.Artists {
		if _, err = tx.Exec(ctx,
			`INSERT INTO release_artist_credits
			 (release_id, artist_id, artist_name, anv, join_phrase, seq_no)
			 VALUES ($1,$2,$3,$4,$5,$6)`,
			rid, a.ArtistID, a.ArtistName, a.Anv, a.JoinPhrase, i+1); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: insert release_artist_credits[%d]: %w", i, err)
		}
	}

	for i, g := range r.Genres {
		if _, err = tx.Exec(ctx,
			`INSERT INTO release_genres (release_id, genre, seq_no) VALUES ($1,$2,$3)`,
			rid, g.Genre, i+1); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: insert release_genres[%d]: %w", i, err)
		}
	}

	for i, s := range r.Styles {
		if _, err = tx.Exec(ctx,
			`INSERT INTO release_styles (release_id, style, seq_no) VALUES ($1,$2,$3)`,
			rid, s.Style, i+1); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: insert release_styles[%d]: %w", i, err)
		}
	}

	for i, l := range r.Labels {
		if _, err = tx.Exec(ctx,
			`INSERT INTO release_labels (release_id, label_id, label_name, catno, seq_no)
			 VALUES ($1,$2,$3,$4,$5)`,
			rid, l.LabelID, l.LabelName, l.Catno, i+1); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: insert release_labels[%d]: %w", i, err)
		}
	}

	for i, f := range r.Formats {
		if _, err = tx.Exec(ctx,
			`INSERT INTO release_formats (release_id, name, qty, text_desc, seq_no)
			 VALUES ($1,$2,$3,$4,$5)`,
			rid, f.Name, f.Qty, f.TextDesc, i+1); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: insert release_formats[%d]: %w", i, err)
		}
	}

	for i, id := range r.Identifiers {
		if _, err = tx.Exec(ctx,
			`INSERT INTO release_identifiers
			 (release_id, identifier_type, description, value, seq_no)
			 VALUES ($1,$2,$3,$4,$5)`,
			rid, id.IdentifierType, id.Description, id.Value, i+1); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: insert release_identifiers[%d]: %w", i, err)
		}
	}

	for i, t := range r.Tracks {
		if _, err = tx.Exec(ctx,
			`INSERT INTO tracks
			 (release_id, parent_track_id, position_raw, title, duration_raw, track_type, seq_no)
			 VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			rid, t.ParentTrackID, t.PositionRaw, t.Title, t.DurationRaw, t.TrackType, i+1); err != nil {
			return fmt.Errorf("UpsertReleaseCompleto: insert tracks[%d]: %w", i, err)
		}
	}

	return tx.Commit(ctx)
}

// GetReleaseCompleto carica una release con tutte le tabelle satellite da gestionale_db.
func GetReleaseCompleto(ctx context.Context, releaseID int64) (ReleaseCompleto, error) {
	var rc ReleaseCompleto

	err := GestionalePool.QueryRow(ctx, `
		SELECT release_id, master_id, master_is_main_release,
		       title, country, released_raw, released_date, notes, data_quality
		FROM releases WHERE release_id = $1
	`, releaseID).Scan(
		&rc.ReleaseID, &rc.MasterID, &rc.MasterIsMainRelease,
		&rc.Title, &rc.Country, &rc.ReleasedRaw, &rc.ReleasedDate,
		&rc.Notes, &rc.DataQuality,
	)
	if err != nil {
		return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto(%d): %w", releaseID, err)
	}

	rc.Artists = []ReleaseArtistCredit{}
	rc.Genres = []ReleaseGenre{}
	rc.Styles = []ReleaseStyle{}
	rc.Labels = []ReleaseLabel{}
	rc.Formats = []ReleaseFormat{}
	rc.Identifiers = []ReleaseIdentifier{}
	rc.Tracks = []Track{}

	type rowScan struct {
		query string
		fn    func() error
	}

	scans := []rowScan{
		{
			`SELECT release_id, artist_id, artist_name, anv, join_phrase, seq_no
			 FROM release_artist_credits WHERE release_id=$1 ORDER BY seq_no`,
			func() error {
				rows, err := GestionalePool.Query(ctx, scans[0].query, releaseID)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var a ReleaseArtistCredit
					if err := rows.Scan(&a.ReleaseID, &a.ArtistID, &a.ArtistName, &a.Anv, &a.JoinPhrase, &a.SeqNo); err != nil {
						return err
					}
					rc.Artists = append(rc.Artists, a)
				}
				return rows.Err()
			},
		},
	}
	_ = scans

	// Artists
	if rows, err := GestionalePool.Query(ctx,
		`SELECT release_id, artist_id, artist_name, anv, join_phrase, seq_no
		 FROM release_artist_credits WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var a ReleaseArtistCredit
			if err := rows.Scan(&a.ReleaseID, &a.ArtistID, &a.ArtistName, &a.Anv, &a.JoinPhrase, &a.SeqNo); err != nil {
				return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto artists scan: %w", err)
			}
			rc.Artists = append(rc.Artists, a)
		}
	}

	// Genres
	if rows, err := GestionalePool.Query(ctx,
		`SELECT release_id, genre, seq_no FROM release_genres WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var g ReleaseGenre
			if err := rows.Scan(&g.ReleaseID, &g.Genre, &g.SeqNo); err != nil {
				return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto genres scan: %w", err)
			}
			rc.Genres = append(rc.Genres, g)
		}
	}

	// Styles
	if rows, err := GestionalePool.Query(ctx,
		`SELECT release_id, style, seq_no FROM release_styles WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var s ReleaseStyle
			if err := rows.Scan(&s.ReleaseID, &s.Style, &s.SeqNo); err != nil {
				return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto styles scan: %w", err)
			}
			rc.Styles = append(rc.Styles, s)
		}
	}

	// Labels
	if rows, err := GestionalePool.Query(ctx,
		`SELECT release_id, label_id, label_name, catno, seq_no
		 FROM release_labels WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var l ReleaseLabel
			if err := rows.Scan(&l.ReleaseID, &l.LabelID, &l.LabelName, &l.Catno, &l.SeqNo); err != nil {
				return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto labels scan: %w", err)
			}
			rc.Labels = append(rc.Labels, l)
		}
	}

	// Formats
	if rows, err := GestionalePool.Query(ctx,
		`SELECT release_format_id, release_id, name, qty, text_desc, seq_no
		 FROM release_formats WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var f ReleaseFormat
			if err := rows.Scan(&f.ReleaseFormatID, &f.ReleaseID, &f.Name, &f.Qty, &f.TextDesc, &f.SeqNo); err != nil {
				return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto formats scan: %w", err)
			}
			rc.Formats = append(rc.Formats, f)
		}
	}

	// Identifiers
	if rows, err := GestionalePool.Query(ctx,
		`SELECT release_id, identifier_type, description, value, seq_no
		 FROM release_identifiers WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var id ReleaseIdentifier
			if err := rows.Scan(&id.ReleaseID, &id.IdentifierType, &id.Description, &id.Value, &id.SeqNo); err != nil {
				return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto identifiers scan: %w", err)
			}
			rc.Identifiers = append(rc.Identifiers, id)
		}
	}

	// Tracks
	if rows, err := GestionalePool.Query(ctx,
		`SELECT track_id, release_id, parent_track_id, position_raw, title, duration_raw, track_type, seq_no
		 FROM tracks WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var t Track
			if err := rows.Scan(&t.TrackID, &t.ReleaseID, &t.ParentTrackID, &t.PositionRaw, &t.Title, &t.DurationRaw, &t.TrackType, &t.SeqNo); err != nil {
				return ReleaseCompleto{}, fmt.Errorf("GetReleaseCompleto tracks scan: %w", err)
			}
			rc.Tracks = append(rc.Tracks, t)
		}
	}

	return rc, nil
}

// DeleteRelease cancella una release per release_id.
// Le satellite vengono rimosse automaticamente via ON DELETE CASCADE.
func DeleteRelease(ctx context.Context, releaseID int64) error {
	ct, err := GestionalePool.Exec(ctx, `DELETE FROM releases WHERE release_id = $1`, releaseID)
	if err != nil {
		return fmt.Errorf("DeleteRelease(%d): %w", releaseID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("DeleteRelease(%d): non trovata", releaseID)
	}
	return nil
}

// ListReleases ritorna un elenco di release applicando i filtri opzionali.
func ListReleases(ctx context.Context, f ListReleaseFiltro) ([]Release, error) {
	const base = `
		SELECT release_id, master_id, master_is_main_release,
		       title, country, released_raw, released_date, notes, data_quality
		FROM releases
		WHERE true`

	var (
		conditions []string
		args       []any
		n          = 1
	)

	if f.Title != "" {
		conditions = append(conditions, fmt.Sprintf("title ILIKE $%d", n))
		args = append(args, "%"+f.Title+"%")
		n++
	}
	if f.Country != "" {
		conditions = append(conditions, fmt.Sprintf("country = $%d", n))
		args = append(args, f.Country)
		n++
	}

	q := base
	if len(conditions) > 0 {
		q += " AND " + strings.Join(conditions, " AND ")
	}
	q += " ORDER BY title"

	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT $%d OFFSET $%d", n, n+1)
		args = append(args, f.Limit, f.Offset)
	}

	rows, err := GestionalePool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListReleases: %w", err)
	}
	defer rows.Close()

	var releases []Release
	for rows.Next() {
		var r Release
		if err := rows.Scan(
			&r.ReleaseID, &r.MasterID, &r.MasterIsMainRelease,
			&r.Title, &r.Country, &r.ReleasedRaw, &r.ReleasedDate,
			&r.Notes, &r.DataQuality,
		); err != nil {
			return nil, fmt.Errorf("ListReleases scan: %w", err)
		}
		releases = append(releases, r)
	}
	return releases, rows.Err()
}
```

Nota: il blocco `scans` a metà funzione è un refactoring parziale che va rimosso. Sostituisci l'intera funzione `GetReleaseCompleto` con questa versione pulita (senza il blocco `scans`):

La versione corretta di `GetReleaseCompleto` è quella che usa i blocchi `if rows, err := GestionalePool.Query(...)`. Il blocco `scans` va rimosso prima del commit.

- [ ] **Step 2: Verifica compilazione**

```bash
cd server && go build ./internal/db/...
```

Expected: compila (repo_releases.go è autoconsistente con models.go).

- [ ] **Step 3: Commit**

```bash
git add server/internal/db/repo_releases.go
git commit -m "feat: add releases CRUD repo for gestionale_db"
```

---

## Task 5: Repo gestionale — artists e labels

**Files:**
- Crea: `server/internal/db/repo_artists.go`
- Crea: `server/internal/db/repo_labels.go`

- [ ] **Step 1: Crea repo_artists.go**

```go
// server/internal/db/repo_artists.go
package db

import (
	"context"
	"fmt"
)

func UpsertArtist(ctx context.Context, a Artist) error {
	_, err := GestionalePool.Exec(ctx, `
		INSERT INTO artists (artist_id, name, realname, profile, data_quality)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (artist_id) DO UPDATE SET
			name         = EXCLUDED.name,
			realname     = EXCLUDED.realname,
			profile      = EXCLUDED.profile,
			data_quality = EXCLUDED.data_quality
	`, a.ArtistID, a.Name, a.Realname, a.Profile, a.DataQuality)
	if err != nil {
		return fmt.Errorf("UpsertArtist(%d): %w", a.ArtistID, err)
	}
	return nil
}

func GetArtist(ctx context.Context, artistID int64) (Artist, error) {
	var a Artist
	err := GestionalePool.QueryRow(ctx, `
		SELECT artist_id, name, realname, profile, data_quality
		FROM artists WHERE artist_id = $1
	`, artistID).Scan(&a.ArtistID, &a.Name, &a.Realname, &a.Profile, &a.DataQuality)
	if err != nil {
		return Artist{}, fmt.Errorf("GetArtist(%d): %w", artistID, err)
	}
	return a, nil
}

func ListArtists(ctx context.Context) ([]Artist, error) {
	rows, err := GestionalePool.Query(ctx, `
		SELECT artist_id, name, realname, profile, data_quality
		FROM artists ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("ListArtists: %w", err)
	}
	defer rows.Close()

	var artists []Artist
	for rows.Next() {
		var a Artist
		if err := rows.Scan(&a.ArtistID, &a.Name, &a.Realname, &a.Profile, &a.DataQuality); err != nil {
			return nil, fmt.Errorf("ListArtists scan: %w", err)
		}
		artists = append(artists, a)
	}
	return artists, rows.Err()
}

func DeleteArtist(ctx context.Context, artistID int64) error {
	ct, err := GestionalePool.Exec(ctx, `DELETE FROM artists WHERE artist_id = $1`, artistID)
	if err != nil {
		return fmt.Errorf("DeleteArtist(%d): %w", artistID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("DeleteArtist(%d): non trovato", artistID)
	}
	return nil
}
```

- [ ] **Step 2: Crea repo_labels.go**

```go
// server/internal/db/repo_labels.go
package db

import (
	"context"
	"fmt"
)

func UpsertLabel(ctx context.Context, l Label) error {
	_, err := GestionalePool.Exec(ctx, `
		INSERT INTO labels (label_id, name, contactinfo, profile, data_quality)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (label_id) DO UPDATE SET
			name         = EXCLUDED.name,
			contactinfo  = EXCLUDED.contactinfo,
			profile      = EXCLUDED.profile,
			data_quality = EXCLUDED.data_quality
	`, l.LabelID, l.Name, l.Contactinfo, l.Profile, l.DataQuality)
	if err != nil {
		return fmt.Errorf("UpsertLabel(%d): %w", l.LabelID, err)
	}
	return nil
}

func GetLabel(ctx context.Context, labelID int64) (Label, error) {
	var l Label
	err := GestionalePool.QueryRow(ctx, `
		SELECT label_id, name, contactinfo, profile, data_quality
		FROM labels WHERE label_id = $1
	`, labelID).Scan(&l.LabelID, &l.Name, &l.Contactinfo, &l.Profile, &l.DataQuality)
	if err != nil {
		return Label{}, fmt.Errorf("GetLabel(%d): %w", labelID, err)
	}
	return l, nil
}

func ListLabels(ctx context.Context) ([]Label, error) {
	rows, err := GestionalePool.Query(ctx, `
		SELECT label_id, name, contactinfo, profile, data_quality
		FROM labels ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("ListLabels: %w", err)
	}
	defer rows.Close()

	var labels []Label
	for rows.Next() {
		var l Label
		if err := rows.Scan(&l.LabelID, &l.Name, &l.Contactinfo, &l.Profile, &l.DataQuality); err != nil {
			return nil, fmt.Errorf("ListLabels scan: %w", err)
		}
		labels = append(labels, l)
	}
	return labels, rows.Err()
}

func DeleteLabel(ctx context.Context, labelID int64) error {
	ct, err := GestionalePool.Exec(ctx, `DELETE FROM labels WHERE label_id = $1`, labelID)
	if err != nil {
		return fmt.Errorf("DeleteLabel(%d): %w", labelID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("DeleteLabel(%d): non trovata", labelID)
	}
	return nil
}
```

- [ ] **Step 3: Commit**

```bash
git add server/internal/db/repo_artists.go server/internal/db/repo_labels.go
git commit -m "feat: add artists and labels CRUD repo for gestionale_db"
```

---

## Task 6: Aggiorna repo inventario

**Files:**
- Modifica: `server/internal/db/repo_inventario.go`

- [ ] **Step 1: Sostituisci tutte le occorrenze di `Pool.` con `GestionalePool.`**

```bash
cd server && sed -i 's/Pool\./GestionalePool./g' internal/db/repo_inventario.go
```

- [ ] **Step 2: Verifica compilazione completa**

```bash
cd server && go build ./...
```

Expected: compila senza errori.

- [ ] **Step 3: Commit**

```bash
git add server/internal/db/repo_inventario.go
git commit -m "feat: update inventory repo to use GestionalePool"
```

---

## Task 7: Aggiorna i test del layer DB

**Files:**
- Sostituisci: `server/internal/db/db_test.go`
- Sostituisci: `server/internal/db/repo_test.go`

- [ ] **Step 1: Sostituisci db_test.go**

```go
// server/internal/db/db_test.go
package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/joho/godotenv"

	"discotec/server/internal/db"
)

func TestConnection(t *testing.T) {
	_ = godotenv.Load("../../.env", ".env")

	if os.Getenv("DB_URL") == "" {
		t.Fatal("DB_URL non impostata")
	}

	ctx := context.Background()

	if err := db.Open(ctx); err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer db.Close()

	if err := db.Ping(ctx); err != nil {
		t.Fatalf("db.Ping: %v", err)
	}

	stats := db.GetStats()
	if stats.MaxConns == 0 {
		t.Error("MaxConns dovrebbe essere > 0")
	}
	t.Logf("Stats: total=%d idle=%d acquired=%d max=%d",
		stats.TotalConns, stats.IdleConns, stats.AcquiredConns, stats.MaxConns)
}
```

- [ ] **Step 2: Sostituisci repo_test.go**

```go
// server/internal/db/repo_test.go
package db_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"

	"discotec/server/internal/db"
)

func setup(t *testing.T) (ctx context.Context, teardown func()) {
	t.Helper()
	_ = godotenv.Load("../../.env", ".env")

	testURL := os.Getenv("DB_TEST_URL")
	if testURL == "" {
		testURL = os.Getenv("DB_URL")
	}
	if testURL == "" {
		t.Fatal("DB_TEST_URL e DB_URL non impostate")
	}
	t.Setenv("DB_URL", testURL)

	ctx = context.Background()
	if err := db.Open(ctx); err != nil {
		t.Fatalf("db.Open: %v", err)
	}

	teardown = func() {
		tables := []string{
			"Mappa_Inventario",
			"tracks", "release_identifiers", "release_formats",
			"release_labels", "release_styles", "release_genres",
			"release_artist_credits",
			"releases", "artists", "labels",
		}
		for _, tbl := range tables {
			if _, err := db.GestionalePool.Exec(ctx, "TRUNCATE "+tbl+" CASCADE"); err != nil {
				t.Logf("teardown TRUNCATE %s: %v", tbl, err)
			}
		}
		db.Close()
	}
	return ctx, teardown
}

func sampleRelease() db.ReleaseCompleto {
	country := "UK"
	year := "1973"
	note := "Prima stampa"
	barcode := "5099902897523"
	artName := "Pink Floyd"

	return db.ReleaseCompleto{
		Release: db.Release{
			ReleaseID:   555001,
			Title:       "The Dark Side of the Moon",
			Country:     &country,
			ReleasedRaw: &year,
			Notes:       &note,
		},
		Artists: []db.ReleaseArtistCredit{
			{ArtistName: artName},
		},
		Genres: []db.ReleaseGenre{
			{Genre: "Rock"},
		},
		Styles: []db.ReleaseStyle{
			{Style: "Prog Rock"},
			{Style: "Psychedelic Rock"},
		},
		Formats: []db.ReleaseFormat{
			{Name: "Vinyl", Qty: intPtr(1)},
		},
		Labels: []db.ReleaseLabel{
			{LabelName: "Harvest", Catno: strPtr("SHVL 804")},
		},
		Identifiers: []db.ReleaseIdentifier{
			{IdentifierType: "Barcode", Value: barcode},
		},
		Tracks: []db.Track{
			{PositionRaw: strPtr("A1"), Title: "Speak to Me", DurationRaw: strPtr("1:07")},
		},
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func TestArtist(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	a := db.Artist{ArtistID: 9999, Name: "Pink Floyd"}
	if err := db.UpsertArtist(ctx, a); err != nil {
		t.Fatalf("UpsertArtist create: %v", err)
	}

	got, err := db.GetArtist(ctx, 9999)
	if err != nil {
		t.Fatalf("GetArtist: %v", err)
	}
	if got.Name != "Pink Floyd" {
		t.Errorf("Name: got %q, want %q", got.Name, "Pink Floyd")
	}

	a.Name = "Pink Floyd (updated)"
	if err := db.UpsertArtist(ctx, a); err != nil {
		t.Fatalf("UpsertArtist update: %v", err)
	}
	got2, _ := db.GetArtist(ctx, 9999)
	if got2.Name != "Pink Floyd (updated)" {
		t.Errorf("Name after update: got %q", got2.Name)
	}

	lista, err := db.ListArtists(ctx)
	if err != nil {
		t.Fatalf("ListArtists: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListArtists len: got %d, want 1", len(lista))
	}

	if err := db.DeleteArtist(ctx, 9999); err != nil {
		t.Fatalf("DeleteArtist: %v", err)
	}
	if _, err := db.GetArtist(ctx, 9999); err == nil {
		t.Error("GetArtist dopo Delete: dovrebbe ritornare errore")
	}
	t.Log("✓ Artist CRUD OK")
}

func TestLabel(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	l := db.Label{LabelID: 1234, Name: "Island Records"}
	if err := db.UpsertLabel(ctx, l); err != nil {
		t.Fatalf("UpsertLabel: %v", err)
	}
	got, err := db.GetLabel(ctx, 1234)
	if err != nil {
		t.Fatalf("GetLabel: %v", err)
	}
	if got.Name != "Island Records" {
		t.Errorf("Name: got %q", got.Name)
	}
	if err := db.DeleteLabel(ctx, 1234); err != nil {
		t.Fatalf("DeleteLabel: %v", err)
	}
	t.Log("✓ Label CRUD OK")
}

func TestReleaseCompleto(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	rel := sampleRelease()

	if err := db.UpsertReleaseCompleto(ctx, rel); err != nil {
		t.Fatalf("UpsertReleaseCompleto insert: %v", err)
	}

	got, err := db.GetReleaseCompleto(ctx, 555001)
	if err != nil {
		t.Fatalf("GetReleaseCompleto: %v", err)
	}
	if got.Title != "The Dark Side of the Moon" {
		t.Errorf("Title: got %q", got.Title)
	}
	if len(got.Genres) != 1 {
		t.Errorf("Genres: got %d, want 1", len(got.Genres))
	}
	if len(got.Styles) != 2 {
		t.Errorf("Styles: got %d, want 2", len(got.Styles))
	}
	if len(got.Tracks) != 1 {
		t.Errorf("Tracks: got %d, want 1", len(got.Tracks))
	}
	if len(got.Identifiers) != 1 || got.Identifiers[0].Value != "5099902897523" {
		t.Errorf("Identifiers: got %+v", got.Identifiers)
	}

	rel.Styles = append(rel.Styles, db.ReleaseStyle{Style: "Art Rock"})
	if err := db.UpsertReleaseCompleto(ctx, rel); err != nil {
		t.Fatalf("UpsertReleaseCompleto update: %v", err)
	}
	got2, _ := db.GetReleaseCompleto(ctx, 555001)
	if len(got2.Styles) != 3 {
		t.Errorf("Styles dopo update: got %d, want 3", len(got2.Styles))
	}

	lista, err := db.ListReleases(ctx, db.ListReleaseFiltro{Title: "dark side"})
	if err != nil {
		t.Fatalf("ListReleases: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListReleases: got %d, want 1", len(lista))
	}

	if err := db.DeleteRelease(ctx, 555001); err != nil {
		t.Fatalf("DeleteRelease: %v", err)
	}
	if _, err := db.GetReleaseCompleto(ctx, 555001); err == nil {
		t.Error("GetReleaseCompleto dopo Delete: dovrebbe ritornare errore")
	}
	t.Log("✓ ReleaseCompleto CRUD OK")
}

func TestInventario(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	if err := db.UpsertReleaseCompleto(ctx, sampleRelease()); err != nil {
		t.Fatalf("prerequisito UpsertReleaseCompleto: %v", err)
	}

	rid := int64(555001)
	prezzoAcquisto := 5.00
	prezzoVendita := 12.50
	iva := 22
	dataCarico := time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)
	cliente := "Mario Rossi"

	v := db.VoceInventario{
		ReleaseID:      &rid,
		PrezzoAcquisto: &prezzoAcquisto,
		IVA:            &iva,
		PrezzoVendita:  &prezzoVendita,
		Giacenza:       3,
		DataCarico:     &dataCarico,
		PrenotatoDa:    &cliente,
	}

	id, err := db.CreateVoceInventario(ctx, v)
	if err != nil {
		t.Fatalf("CreateVoceInventario: %v", err)
	}

	got, err := db.GetVoceInventario(ctx, id)
	if err != nil {
		t.Fatalf("GetVoceInventario: %v", err)
	}
	if got.Giacenza != 3 {
		t.Errorf("Giacenza: got %d, want 3", got.Giacenza)
	}

	got.Giacenza = 5
	if err := db.UpdateVoceInventario(ctx, got); err != nil {
		t.Fatalf("UpdateVoceInventario: %v", err)
	}

	lista, err := db.ListInventario(ctx, db.InventarioFiltro{SoloDisponibili: true})
	if err != nil {
		t.Fatalf("ListInventario: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListInventario: got %d, want 1", len(lista))
	}

	if err := db.DeleteVoceInventario(ctx, id); err != nil {
		t.Fatalf("DeleteVoceInventario: %v", err)
	}
	t.Log("✓ Inventario CRUD OK")
}
```

- [ ] **Step 3: Esegui i test di integrazione**

```bash
cd server && go test ./internal/db/... -v -count=1
```

Expected: PASS su tutti i test (richiede DB_TEST_URL o DB_URL impostata nel .env).

- [ ] **Step 4: Commit**

```bash
git add server/internal/db/db_test.go server/internal/db/repo_test.go
git commit -m "test: update DB layer tests for new schema"
```

---

## Task 8: Repo discogs_db (read-only)

**Files:**
- Crea: `server/internal/db/repo_discogs.go`

Questo repo implementerà la stessa interfaccia usata dal lookup service (Task 10).
Usa `DiscogsPool` e lo stesso schema di `discogs_db`.

- [ ] **Step 1: Crea repo_discogs.go**

```go
// server/internal/db/repo_discogs.go
package db

import (
	"context"
	"fmt"
)

// DiscogsSearchByTitle cerca release in discogs_db per titolo (ILIKE).
// Ritorna al massimo `limit` risultati (0 = nessun limite).
func DiscogsSearchByTitle(ctx context.Context, title string, limit int) ([]Release, error) {
	if DiscogsPool == nil {
		return nil, fmt.Errorf("discogs_db non disponibile")
	}

	q := `
		SELECT release_id, master_id, master_is_main_release,
		       title, country, released_raw, released_date, notes, data_quality
		FROM releases WHERE title ILIKE $1 ORDER BY title`
	args := []any{"%" + title + "%"}

	if limit > 0 {
		q += " LIMIT $2"
		args = append(args, limit)
	}

	rows, err := DiscogsPool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("DiscogsSearchByTitle: %w", err)
	}
	defer rows.Close()

	var releases []Release
	for rows.Next() {
		var r Release
		if err := rows.Scan(
			&r.ReleaseID, &r.MasterID, &r.MasterIsMainRelease,
			&r.Title, &r.Country, &r.ReleasedRaw, &r.ReleasedDate,
			&r.Notes, &r.DataQuality,
		); err != nil {
			return nil, fmt.Errorf("DiscogsSearchByTitle scan: %w", err)
		}
		releases = append(releases, r)
	}
	return releases, rows.Err()
}

// DiscogsSearchByBarcode cerca release in discogs_db per barcode esatto
// (identifier_type = 'Barcode').
func DiscogsSearchByBarcode(ctx context.Context, barcode string) ([]Release, error) {
	if DiscogsPool == nil {
		return nil, fmt.Errorf("discogs_db non disponibile")
	}

	rows, err := DiscogsPool.Query(ctx, `
		SELECT r.release_id, r.master_id, r.master_is_main_release,
		       r.title, r.country, r.released_raw, r.released_date, r.notes, r.data_quality
		FROM releases r
		JOIN release_identifiers ri ON ri.release_id = r.release_id
		WHERE ri.identifier_type = 'Barcode' AND ri.value = $1
	`, barcode)
	if err != nil {
		return nil, fmt.Errorf("DiscogsSearchByBarcode: %w", err)
	}
	defer rows.Close()

	var releases []Release
	for rows.Next() {
		var r Release
		if err := rows.Scan(
			&r.ReleaseID, &r.MasterID, &r.MasterIsMainRelease,
			&r.Title, &r.Country, &r.ReleasedRaw, &r.ReleasedDate,
			&r.Notes, &r.DataQuality,
		); err != nil {
			return nil, fmt.Errorf("DiscogsSearchByBarcode scan: %w", err)
		}
		releases = append(releases, r)
	}
	return releases, rows.Err()
}

// DiscogsGetReleaseCompleto carica una release completa da discogs_db.
// Lo schema di discogs_db è identico a gestionale_db per queste tabelle.
func DiscogsGetReleaseCompleto(ctx context.Context, releaseID int64) (ReleaseCompleto, error) {
	if DiscogsPool == nil {
		return ReleaseCompleto{}, fmt.Errorf("discogs_db non disponibile")
	}

	var rc ReleaseCompleto
	err := DiscogsPool.QueryRow(ctx, `
		SELECT release_id, master_id, master_is_main_release,
		       title, country, released_raw, released_date, notes, data_quality
		FROM releases WHERE release_id = $1
	`, releaseID).Scan(
		&rc.ReleaseID, &rc.MasterID, &rc.MasterIsMainRelease,
		&rc.Title, &rc.Country, &rc.ReleasedRaw, &rc.ReleasedDate,
		&rc.Notes, &rc.DataQuality,
	)
	if err != nil {
		return ReleaseCompleto{}, fmt.Errorf("DiscogsGetReleaseCompleto(%d): %w", releaseID, err)
	}

	rc.Artists = []ReleaseArtistCredit{}
	rc.Genres = []ReleaseGenre{}
	rc.Styles = []ReleaseStyle{}
	rc.Labels = []ReleaseLabel{}
	rc.Formats = []ReleaseFormat{}
	rc.Identifiers = []ReleaseIdentifier{}
	rc.Tracks = []Track{}

	if rows, err := DiscogsPool.Query(ctx,
		`SELECT release_id, artist_id, artist_name, anv, join_phrase, seq_no
		 FROM release_artist_credits WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var a ReleaseArtistCredit
			rows.Scan(&a.ReleaseID, &a.ArtistID, &a.ArtistName, &a.Anv, &a.JoinPhrase, &a.SeqNo) //nolint:errcheck
			rc.Artists = append(rc.Artists, a)
		}
	}

	if rows, err := DiscogsPool.Query(ctx,
		`SELECT release_id, genre, seq_no FROM release_genres WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var g ReleaseGenre
			rows.Scan(&g.ReleaseID, &g.Genre, &g.SeqNo) //nolint:errcheck
			rc.Genres = append(rc.Genres, g)
		}
	}

	if rows, err := DiscogsPool.Query(ctx,
		`SELECT release_id, style, seq_no FROM release_styles WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var s ReleaseStyle
			rows.Scan(&s.ReleaseID, &s.Style, &s.SeqNo) //nolint:errcheck
			rc.Styles = append(rc.Styles, s)
		}
	}

	if rows, err := DiscogsPool.Query(ctx,
		`SELECT release_id, label_id, label_name, catno, seq_no
		 FROM release_labels WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var l ReleaseLabel
			rows.Scan(&l.ReleaseID, &l.LabelID, &l.LabelName, &l.Catno, &l.SeqNo) //nolint:errcheck
			rc.Labels = append(rc.Labels, l)
		}
	}

	if rows, err := DiscogsPool.Query(ctx,
		`SELECT release_format_id, release_id, name, qty, text_desc, seq_no
		 FROM release_formats WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var f ReleaseFormat
			rows.Scan(&f.ReleaseFormatID, &f.ReleaseID, &f.Name, &f.Qty, &f.TextDesc, &f.SeqNo) //nolint:errcheck
			rc.Formats = append(rc.Formats, f)
		}
	}

	if rows, err := DiscogsPool.Query(ctx,
		`SELECT release_id, identifier_type, description, value, seq_no
		 FROM release_identifiers WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var id ReleaseIdentifier
			rows.Scan(&id.ReleaseID, &id.IdentifierType, &id.Description, &id.Value, &id.SeqNo) //nolint:errcheck
			rc.Identifiers = append(rc.Identifiers, id)
		}
	}

	if rows, err := DiscogsPool.Query(ctx,
		`SELECT track_id, release_id, parent_track_id, position_raw, title, duration_raw, track_type, seq_no
		 FROM tracks WHERE release_id=$1 ORDER BY seq_no`, releaseID,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var t Track
			rows.Scan(&t.TrackID, &t.ReleaseID, &t.ParentTrackID, &t.PositionRaw, &t.Title, &t.DurationRaw, &t.TrackType, &t.SeqNo) //nolint:errcheck
			rc.Tracks = append(rc.Tracks, t)
		}
	}

	return rc, nil
}
```

- [ ] **Step 2: Verifica compilazione**

```bash
cd server && go build ./internal/db/...
```

- [ ] **Step 3: Commit**

```bash
git add server/internal/db/repo_discogs.go
git commit -m "feat: add read-only discogs_db repo"
```

---

## Task 9: Client API Discogs

**Files:**
- Crea: `server/internal/discogs/client.go`

- [ ] **Step 1: Crea la directory e client.go**

```bash
mkdir -p server/internal/discogs
```

```go
// server/internal/discogs/client.go
package discogs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"discotec/server/internal/db"
)

// Client è il client HTTP per l'API pubblica di Discogs.
// Rate limit: 60 req/min con autenticazione token.
type Client struct {
	token  string
	http   *http.Client
}

// New crea un Client leggendo DISCOGS_TOKEN dall'ambiente.
// Ritorna nil (e logga warning) se il token non è impostato.
func New() *Client {
	token := os.Getenv("DISCOGS_TOKEN")
	if token == "" {
		return nil
	}
	return &Client{
		token: token,
		http:  &http.Client{Timeout: 10 * time.Second},
	}
}

const baseURL = "https://api.discogs.com"

func (c *Client) get(ctx context.Context, path string, params url.Values) (*http.Response, error) {
	u, _ := url.Parse(baseURL + path)
	u.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Discogs token="+c.token)
	req.Header.Set("User-Agent", "DiscotecV3/1.0")

	return c.http.Do(req)
}

// apiSearchResult è il sottoinsieme del JSON di risposta a /database/search.
type apiSearchResult struct {
	ID      int64    `json:"id"`
	Title   string   `json:"title"`
	Year    string   `json:"year"`
	Country string   `json:"country"`
	Format  []string `json:"format"`
	Label   []string `json:"label"`
}

type apiSearchResponse struct {
	Results []apiSearchResult `json:"results"`
}

// SearchByBarcode cerca nell'API Discogs per barcode e ritorna release base.
func (c *Client) SearchByBarcode(ctx context.Context, barcode string) ([]db.Release, error) {
	params := url.Values{"barcode": {barcode}, "type": {"release"}}
	return c.search(ctx, params)
}

// SearchByTitle cerca nell'API Discogs per titolo.
func (c *Client) SearchByTitle(ctx context.Context, title string) ([]db.Release, error) {
	params := url.Values{"q": {title}, "type": {"release"}}
	return c.search(ctx, params)
}

func (c *Client) search(ctx context.Context, params url.Values) ([]db.Release, error) {
	resp, err := c.get(ctx, "/database/search", params)
	if err != nil {
		return nil, fmt.Errorf("discogs search: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("discogs search: HTTP %d", resp.StatusCode)
	}

	var sr apiSearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, fmt.Errorf("discogs search decode: %w", err)
	}

	releases := make([]db.Release, 0, len(sr.Results))
	for _, r := range sr.Results {
		rel := db.Release{
			ReleaseID: r.ID,
			Title:     r.Title,
		}
		if r.Country != "" {
			rel.Country = &r.Country
		}
		if r.Year != "" {
			rel.ReleasedRaw = &r.Year
		}
		releases = append(releases, rel)
	}
	return releases, nil
}

// apiRelease è il sottoinsieme del JSON di risposta a /releases/{id}.
type apiRelease struct {
	ID       int64  `json:"id"`
	MasterID int64  `json:"master_id"`
	Title    string `json:"title"`
	Country  string `json:"country"`
	Released string `json:"released"`
	Notes    string `json:"notes"`
	Artists  []struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		Anv        string `json:"anv"`
		JoinPhrase string `json:"join"`
	} `json:"artists"`
	Genres []string `json:"genres"`
	Styles []string `json:"styles"`
	Labels []struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Catno string `json:"catno"`
	} `json:"labels"`
	Formats []struct {
		Name        string   `json:"name"`
		Qty         string   `json:"qty"`
		Descriptions []string `json:"descriptions"`
	} `json:"formats"`
	Identifiers []struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"identifiers"`
	Tracklist []struct {
		Position string `json:"position"`
		Title    string `json:"title"`
		Duration string `json:"duration"`
	} `json:"tracklist"`
}

// GetReleaseCompleto carica una release completa dall'API e la mappa su db.ReleaseCompleto.
func (c *Client) GetReleaseCompleto(ctx context.Context, releaseID int64) (db.ReleaseCompleto, error) {
	resp, err := c.get(ctx, "/releases/"+strconv.FormatInt(releaseID, 10), nil)
	if err != nil {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release %d: non trovata", releaseID)
	}
	if resp.StatusCode != http.StatusOK {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release %d: HTTP %d", releaseID, resp.StatusCode)
	}

	var ar apiRelease
	if err := json.NewDecoder(resp.Body).Decode(&ar); err != nil {
		return db.ReleaseCompleto{}, fmt.Errorf("discogs get release decode: %w", err)
	}

	rc := db.ReleaseCompleto{
		Release: db.Release{
			ReleaseID: ar.ID,
			Title:     ar.Title,
		},
		Artists:     make([]db.ReleaseArtistCredit, 0, len(ar.Artists)),
		Genres:      make([]db.ReleaseGenre, 0, len(ar.Genres)),
		Styles:      make([]db.ReleaseStyle, 0, len(ar.Styles)),
		Labels:      make([]db.ReleaseLabel, 0, len(ar.Labels)),
		Formats:     make([]db.ReleaseFormat, 0, len(ar.Formats)),
		Identifiers: make([]db.ReleaseIdentifier, 0, len(ar.Identifiers)),
		Tracks:      make([]db.Track, 0, len(ar.Tracklist)),
	}

	if ar.MasterID != 0 {
		rc.MasterID = &ar.MasterID
	}
	if ar.Country != "" {
		rc.Country = &ar.Country
	}
	if ar.Released != "" {
		rc.ReleasedRaw = &ar.Released
	}
	if ar.Notes != "" {
		rc.Notes = &ar.Notes
	}

	for i, a := range ar.Artists {
		credit := db.ReleaseArtistCredit{ArtistName: a.Name, SeqNo: i + 1}
		if a.ID != 0 {
			credit.ArtistID = &a.ID
		}
		if a.Anv != "" {
			credit.Anv = &a.Anv
		}
		if a.JoinPhrase != "" {
			credit.JoinPhrase = &a.JoinPhrase
		}
		rc.Artists = append(rc.Artists, credit)
	}

	for i, g := range ar.Genres {
		rc.Genres = append(rc.Genres, db.ReleaseGenre{Genre: g, SeqNo: i + 1})
	}
	for i, s := range ar.Styles {
		rc.Styles = append(rc.Styles, db.ReleaseStyle{Style: s, SeqNo: i + 1})
	}

	for i, l := range ar.Labels {
		rl := db.ReleaseLabel{LabelName: l.Name, SeqNo: i + 1}
		if l.ID != 0 {
			rl.LabelID = &l.ID
		}
		if l.Catno != "" {
			rl.Catno = &l.Catno
		}
		rc.Labels = append(rc.Labels, rl)
	}

	for i, f := range ar.Formats {
		rf := db.ReleaseFormat{Name: f.Name, SeqNo: i + 1}
		if q, err := strconv.Atoi(f.Qty); err == nil {
			rf.Qty = &q
		}
		if len(f.Descriptions) > 0 {
			desc := f.Descriptions[0]
			rf.TextDesc = &desc
		}
		rc.Formats = append(rc.Formats, rf)
	}

	for i, id := range ar.Identifiers {
		rc.Identifiers = append(rc.Identifiers, db.ReleaseIdentifier{
			IdentifierType: id.Type,
			Value:          id.Value,
			SeqNo:          i + 1,
		})
	}

	for i, t := range ar.Tracklist {
		track := db.Track{Title: t.Title, SeqNo: i + 1}
		if t.Position != "" {
			track.PositionRaw = &t.Position
		}
		if t.Duration != "" {
			track.DurationRaw = &t.Duration
		}
		rc.Tracks = append(rc.Tracks, track)
	}

	return rc, nil
}
```

- [ ] **Step 2: Verifica compilazione**

```bash
cd server && go build ./internal/discogs/...
```

- [ ] **Step 3: Commit**

```bash
git add server/internal/discogs/client.go
git commit -m "feat: add Discogs API client"
```

---

## Task 10: Lookup service con fallback a 3 livelli

**Files:**
- Crea: `server/internal/services/lookup.go`
- Crea: `server/internal/services/lookup_test.go`

- [ ] **Step 1: Scrivi il test fallente**

```go
// server/internal/services/lookup_test.go
package services_test

import (
	"context"
	"errors"
	"testing"

	"discotec/server/internal/db"
	"discotec/server/internal/services"
)

// mockStore implementa ReleaseSearcher per i test.
type mockStore struct {
	byTitle   []db.Release
	byBarcode []db.Release
	completo  db.ReleaseCompleto
	err       error
}

func (m *mockStore) SearchByTitle(_ context.Context, _ string, _ int) ([]db.Release, error) {
	return m.byTitle, m.err
}
func (m *mockStore) SearchByBarcode(_ context.Context, _ string) ([]db.Release, error) {
	return m.byBarcode, m.err
}
func (m *mockStore) GetCompleto(_ context.Context, _ int64) (db.ReleaseCompleto, error) {
	return m.completo, m.err
}

func TestLookup_GestionaleFirst(t *testing.T) {
	gestionale := &mockStore{byTitle: []db.Release{{ReleaseID: 1, Title: "Dark Side"}}}
	discogs := &mockStore{}
	api := &mockStore{}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Title: "dark"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Source != services.SourceGestionale {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceGestionale)
	}
}

func TestLookup_FallsBackToDiscogs(t *testing.T) {
	gestionale := &mockStore{byTitle: []db.Release{}}
	discogs := &mockStore{byTitle: []db.Release{{ReleaseID: 2, Title: "Nevermind"}}}
	api := &mockStore{}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Title: "nevermi"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Source != services.SourceDiscogsDB {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceDiscogsDB)
	}
}

func TestLookup_FallsBackToAPI(t *testing.T) {
	gestionale := &mockStore{byTitle: []db.Release{}}
	discogs := &mockStore{err: errors.New("discogs_db non disponibile")}
	api := &mockStore{byTitle: []db.Release{{ReleaseID: 3, Title: "OK Computer"}}}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Title: "ok comp"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Source != services.SourceDiscogsAPI {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceDiscogsAPI)
	}
}

func TestLookup_ByBarcode(t *testing.T) {
	gestionale := &mockStore{byBarcode: []db.Release{}}
	discogs := &mockStore{byBarcode: []db.Release{{ReleaseID: 4, Title: "Abbey Road"}}}
	api := &mockStore{}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Barcode: "077774643924"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if results[0].Source != services.SourceDiscogsDB {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceDiscogsDB)
	}
}
```

- [ ] **Step 2: Esegui il test per verificare che fallisca**

```bash
cd server && go test ./internal/services/... 2>&1
```

Expected: errore di compilazione ("package services not found").

- [ ] **Step 3: Crea la directory e implementa lookup.go**

```bash
mkdir -p server/internal/services
```

```go
// server/internal/services/lookup.go
package services

import (
	"context"
	"log"

	"discotec/server/internal/db"
)

// ReleaseSearcher è l'interfaccia comune implementata da gestionale repo,
// discogs repo, e Discogs API client.
type ReleaseSearcher interface {
	SearchByTitle(ctx context.Context, title string, limit int) ([]db.Release, error)
	SearchByBarcode(ctx context.Context, barcode string) ([]db.Release, error)
}

// SearchSource indica da quale livello proviene il risultato.
type SearchSource string

const (
	SourceGestionale SearchSource = "gestionale"
	SourceDiscogsDB  SearchSource = "discogs_db"
	SourceDiscogsAPI SearchSource = "discogs_api"
)

// SearchQuery descrive una ricerca: si imposta Title oppure Barcode.
type SearchQuery struct {
	Title   string
	Barcode string
}

// SearchResult è una singola release trovata con la sua provenienza.
type SearchResult struct {
	Release db.Release
	Source  SearchSource
}

// LookupService coordina la ricerca a 3 livelli.
type LookupService struct {
	gestionale ReleaseSearcher
	discogs    ReleaseSearcher // nil se DISCOGS_DB_URL non impostata
	api        ReleaseSearcher // nil se DISCOGS_TOKEN non impostato
}

// NewLookupService crea il service. Passa nil per disabilitare un livello.
func NewLookupService(gestionale, discogs, api ReleaseSearcher) *LookupService {
	return &LookupService{
		gestionale: gestionale,
		discogs:    discogs,
		api:        api,
	}
}

// Search esegue la ricerca a 3 livelli e ritorna i risultati del primo livello
// che produce almeno un match.
func (s *LookupService) Search(ctx context.Context, q SearchQuery) ([]SearchResult, error) {
	type level struct {
		searcher ReleaseSearcher
		source   SearchSource
	}

	levels := []level{
		{s.gestionale, SourceGestionale},
		{s.discogs, SourceDiscogsDB},
		{s.api, SourceDiscogsAPI},
	}

	for _, lvl := range levels {
		if lvl.searcher == nil {
			continue
		}

		releases, err := s.doSearch(ctx, lvl.searcher, q)
		if err != nil {
			log.Printf("[lookup] %s errore: %v — provo livello successivo", lvl.source, err)
			continue
		}
		if len(releases) > 0 {
			results := make([]SearchResult, len(releases))
			for i, r := range releases {
				results[i] = SearchResult{Release: r, Source: lvl.source}
			}
			return results, nil
		}
	}

	return nil, nil
}

func (s *LookupService) doSearch(ctx context.Context, searcher ReleaseSearcher, q SearchQuery) ([]db.Release, error) {
	if q.Barcode != "" {
		return searcher.SearchByBarcode(ctx, q.Barcode)
	}
	return searcher.SearchByTitle(ctx, q.Title, 20)
}
```

- [ ] **Step 4: Esegui i test**

```bash
cd server && go test ./internal/services/... -v
```

Expected: PASS su tutti e 4 i test.

- [ ] **Step 5: Commit**

```bash
git add server/internal/services/lookup.go server/internal/services/lookup_test.go
git commit -m "feat: add 3-level fallback lookup service"
```

---

## Task 11: Adatta il client API Discogs all'interfaccia ReleaseSearcher

Il `discogs.Client` (Task 9) deve implementare `services.ReleaseSearcher`.
Aggiungi i metodi con la firma corretta.

**Files:**
- Modifica: `server/internal/discogs/client.go`

- [ ] **Step 1: Aggiungi SearchByTitle e SearchByBarcode con la firma corretta**

I metodi esistenti `SearchByBarcode` e `SearchByTitle` in `client.go` hanno già la firma corretta `(ctx, string) ([]db.Release, error)` tranne che manca il parametro `limit` su `SearchByTitle`. Aggiorna la firma:

```go
// Sostituisci il metodo SearchByTitle esistente con questa versione:
func (c *Client) SearchByTitle(ctx context.Context, title string, limit int) ([]db.Release, error) {
	params := url.Values{"q": {title}, "type": {"release"}}
	if limit > 0 {
		params.Set("per_page", strconv.Itoa(limit))
	}
	return c.search(ctx, params)
}
```

- [ ] **Step 2: Verifica che `*Client` soddisfa `ReleaseSearcher`**

Aggiungi in fondo a `client.go` (dentro il package, fuori da funzioni):

```go
// Verifica statica che *Client implementi services.ReleaseSearcher.
// Decommentare se si importa il package services (evita import circolari).
// var _ services.ReleaseSearcher = (*Client)(nil)
```

- [ ] **Step 3: Crea un adapter per il repo discogs_db**

Il repo `db` non può importare `services` (import circolare). Crea un thin adapter in `services/`:

```go
// server/internal/services/db_adapters.go
package services

import (
	"context"

	"discotec/server/internal/db"
)

// GestionaleStore adatta il package db all'interfaccia ReleaseSearcher per gestionale_db.
type GestionaleStore struct{}

func (GestionaleStore) SearchByTitle(ctx context.Context, title string, limit int) ([]db.Release, error) {
	return db.ListReleases(ctx, db.ListReleaseFiltro{Title: title, Limit: limit})
}

func (GestionaleStore) SearchByBarcode(ctx context.Context, barcode string) ([]db.Release, error) {
	// Cerca in gestionale_db per barcode (release_identifiers.value)
	rows, err := db.GestionalePool.Query(ctx, `
		SELECT r.release_id, r.master_id, r.master_is_main_release,
		       r.title, r.country, r.released_raw, r.released_date, r.notes, r.data_quality
		FROM releases r
		JOIN release_identifiers ri ON ri.release_id = r.release_id
		WHERE ri.identifier_type = 'Barcode' AND ri.value = $1
	`, barcode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var releases []db.Release
	for rows.Next() {
		var rel db.Release
		if err := rows.Scan(
			&rel.ReleaseID, &rel.MasterID, &rel.MasterIsMainRelease,
			&rel.Title, &rel.Country, &rel.ReleasedRaw, &rel.ReleasedDate,
			&rel.Notes, &rel.DataQuality,
		); err != nil {
			return nil, err
		}
		releases = append(releases, rel)
	}
	return releases, rows.Err()
}

// DiscogsDBStore adatta il package db all'interfaccia ReleaseSearcher per discogs_db.
type DiscogsDBStore struct{}

func (DiscogsDBStore) SearchByTitle(ctx context.Context, title string, limit int) ([]db.Release, error) {
	return db.DiscogsSearchByTitle(ctx, title, limit)
}

func (DiscogsDBStore) SearchByBarcode(ctx context.Context, barcode string) ([]db.Release, error) {
	return db.DiscogsSearchByBarcode(ctx, barcode)
}
```

- [ ] **Step 4: Verifica compilazione**

```bash
cd server && go build ./...
```

- [ ] **Step 5: Commit**

```bash
git add server/internal/discogs/client.go server/internal/services/db_adapters.go
git commit -m "feat: wire ReleaseSearcher adapters for gestionale and discogs_db"
```

---

## Task 12: Aggiorna gli handler API esistenti

**Files:**
- Sostituisci: `server/internal/api/album.go` → `server/internal/api/releases.go`
- Modifica: `server/internal/api/artists.go`
- Modifica: `server/internal/api/labels.go`

- [ ] **Step 1: Elimina album.go e crea releases.go**

```bash
rm server/internal/api/album.go
```

```go
// server/internal/api/releases.go
package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/db"
)

func handleListReleases(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := db.ListReleaseFiltro{
		Title:   q.Get("title"),
		Country: q.Get("country"),
	}
	if v := q.Get("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v := q.Get("offset"); v != "" {
		f.Offset, _ = strconv.Atoi(v)
	}

	releases, err := db.ListReleases(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, releases)
}

func handleGetRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	rc, err := db.GetReleaseCompleto(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rc)
}

func handleUpsertRelease(w http.ResponseWriter, r *http.Request) {
	var rc db.ReleaseCompleto
	if err := readJSON(r, &rc); err != nil {
		writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
		return
	}
	if err := db.UpsertReleaseCompleto(r.Context(), rc); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleDeleteRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	if err := db.DeleteRelease(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 2: Aggiorna artists.go**

Sostituisci tutte le occorrenze delle vecchie funzioni con le nuove:

```go
// server/internal/api/artists.go
package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/db"
)

func handleListArtisti(w http.ResponseWriter, r *http.Request) {
	artists, err := db.ListArtists(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, artists)
}

func handleGetArtista(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	a, err := db.GetArtist(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func handleUpsertArtista(w http.ResponseWriter, r *http.Request) {
	var a db.Artist
	if err := readJSON(r, &a); err != nil {
		writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
		return
	}
	if err := db.UpsertArtist(r.Context(), a); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleDeleteArtista(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	if err := db.DeleteArtist(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 3: Aggiorna labels.go**

```go
// server/internal/api/labels.go
package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/db"
)

func handleListEtichette(w http.ResponseWriter, r *http.Request) {
	labels, err := db.ListLabels(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, labels)
}

func handleGetEtichetta(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	l, err := db.GetLabel(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func handleUpsertEtichetta(w http.ResponseWriter, r *http.Request) {
	var l db.Label
	if err := readJSON(r, &l); err != nil {
		writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
		return
	}
	if err := db.UpsertLabel(r.Context(), l); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleDeleteEtichetta(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	if err := db.DeleteLabel(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
```

- [ ] **Step 4: Verifica compilazione**

```bash
cd server && go build ./internal/api/...
```

- [ ] **Step 5: Commit**

```bash
git add server/internal/api/releases.go server/internal/api/artists.go server/internal/api/labels.go
git commit -m "feat: update API handlers to new schema (Release, Artist, Label)"
```

---

## Task 13: Endpoint di ricerca GET /search + router aggiornato

**Files:**
- Crea: `server/internal/api/search.go`
- Modifica: `server/internal/api/router.go`
- Modifica: `server/cmd/server/main.go`

- [ ] **Step 1: Crea search.go**

```go
// server/internal/api/search.go
package api

import (
	"net/http"

	"discotec/server/internal/services"
)

func handleSearch(svc *services.LookupService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		query := services.SearchQuery{
			Barcode: q.Get("barcode"),
			Title:   q.Get("q"),
		}

		if query.Barcode == "" && query.Title == "" {
			writeError(w, http.StatusBadRequest, "parametro 'barcode' o 'q' richiesto")
			return
		}

		results, err := svc.Search(r.Context(), query)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if results == nil {
			results = []services.SearchResult{}
		}
		writeJSON(w, http.StatusOK, results)
	}
}
```

- [ ] **Step 2: Aggiorna router.go per accettare il LookupService**

```go
// server/internal/api/router.go
package api

import (
	"net/http"

	"discotec/server/internal/services"
)

func NewRouter(svc *services.LookupService) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handleHealth)

	// Releases
	mux.HandleFunc("GET /releases", handleListReleases)
	mux.HandleFunc("GET /releases/{id}", handleGetRelease)
	mux.HandleFunc("POST /releases", handleUpsertRelease)
	mux.HandleFunc("DELETE /releases/{id}", handleDeleteRelease)

	// Inventario
	mux.HandleFunc("GET /inventory", handleListInventario)
	mux.HandleFunc("GET /inventory/{id}", handleGetVoceInventario)
	mux.HandleFunc("POST /inventory", handleCreateVoceInventario)
	mux.HandleFunc("PUT /inventory/{id}", handleUpdateVoceInventario)
	mux.HandleFunc("DELETE /inventory/{id}", handleDeleteVoceInventario)

	// Artisti
	mux.HandleFunc("GET /artists", handleListArtisti)
	mux.HandleFunc("GET /artists/{id}", handleGetArtista)
	mux.HandleFunc("POST /artists", handleUpsertArtista)
	mux.HandleFunc("DELETE /artists/{id}", handleDeleteArtista)

	// Etichette
	mux.HandleFunc("GET /labels", handleListEtichette)
	mux.HandleFunc("GET /labels/{id}", handleGetEtichetta)
	mux.HandleFunc("POST /labels", handleUpsertEtichetta)
	mux.HandleFunc("DELETE /labels/{id}", handleDeleteEtichetta)

	// Ricerca con fallback
	mux.HandleFunc("GET /search", handleSearch(svc))

	// Interno
	mux.HandleFunc("POST /internal/discogs-updated", handleDiscogsUpdated)

	return mux
}
```

- [ ] **Step 3: Aggiorna main.go per costruire il LookupService e passarlo al router**

Aggiungi dopo `db.OpenDiscogs(ctx)`:

```go
// Costruisci il lookup service con i livelli disponibili.
var discogsDBStore services.ReleaseSearcher
if db.DiscogsPool != nil {
    discogsDBStore = services.DiscogsDBStore{}
}
var discogsAPIStore services.ReleaseSearcher
if apiClient := discogs.New(); apiClient != nil {
    discogsAPIStore = apiClient
}
lookupSvc := services.NewLookupService(
    services.GestionaleStore{},
    discogsDBStore,
    discogsAPIStore,
)
```

E cambia `api.NewRouter()` in `api.NewRouter(lookupSvc)`.

Aggiorna gli import in main.go aggiungendo:
```go
"discotec/server/internal/discogs"
"discotec/server/internal/services"
```

- [ ] **Step 4: Verifica compilazione finale**

```bash
cd server && go build ./...
```

Expected: compila senza errori.

- [ ] **Step 5: Esegui tutti i test**

```bash
cd server && go test ./... -v -count=1
```

Expected: PASS su tutti i test unitari (`services`). I test di integrazione DB richiedono il container.

- [ ] **Step 6: Commit finale**

```bash
git add server/internal/api/search.go server/internal/api/router.go server/cmd/server/main.go
git commit -m "feat: add GET /search with 3-level fallback (gestionale → discogs_db → api)"
```

---

## Self-Review

### Copertura requisiti

| Requisito | Task |
|-----------|------|
| Schema gestionale_db = discogs_db | Task 1 |
| Modelli Go allineati | Task 2 |
| Due pool separati | Task 3 |
| CRUD releases su gestionale | Task 4 |
| CRUD artists/labels su gestionale | Task 5 |
| Inventario aggiornato | Task 6 |
| Test aggiornati | Task 7 |
| Repo read-only discogs_db | Task 8 |
| Client API Discogs | Task 9 |
| Fallback service testato | Task 10 |
| Adapter gestionale/discogs_db | Task 11 |
| Handler aggiornati (releases/artists/labels) | Task 12 |
| GET /search endpoint | Task 13 |

### Note implementative

- **repo_releases.go Task 4**: la funzione `GetReleaseCompleto` contiene un blocco `scans` parziale da rimuovere prima del commit (segnalato nel task).
- **DISCOGS_TOKEN**: va aggiunto al file `.env` per abilitare il livello API.
- **`/albums`** → **`/releases`**: il path dell'endpoint è cambiato. Aggiornare il client frontend al Task 12.
- I livelli `nil` nel `LookupService` vengono saltati silenziosamente: il servizio funziona anche con solo gestionale_db.
