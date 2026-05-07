package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const batchSize = 2000

// ─────────────────────────────────────────────
// Pipeline
// ─────────────────────────────────────────────

// captureElement re-encodes a complete XML element (start tag + children + end tag)
// so that it can be parsed independently in a worker goroutine.
func captureElement(dec *xml.Decoder, start xml.StartElement) ([]byte, error) {
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	if err := enc.EncodeToken(start); err != nil {
		return nil, err
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		if err := enc.EncodeToken(tok); err != nil {
			return nil, err
		}
		switch tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if err := enc.Flush(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// runEntityPipeline implements the Reader → N parsers → Writer pipeline for any entity type T.
// skip is the number of elements to fast-forward past (from checkpoint).
// onProgress is called after each batch with the cumulative count (skip + processed).
func runEntityPipeline[T any](
	ctx context.Context,
	gzPath string,
	elemTag string,
	parseFn func([]byte) (T, bool),
	writeFn func(context.Context, *pgxpool.Pool, []T) error,
	pool *pgxpool.Pool,
	skip int64,
	onProgress func(int64),
) error {
	f, err := os.Open(gzPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", gzPath, err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("gzip: %w", err)
	}
	defer gz.Close()

	nWorkers := max(1, runtime.NumCPU()-2)
	rawCh := make(chan []byte, 5000)
	recordCh := make(chan T, 5000)
	readerDone := make(chan error, 1)

	go func() {
		defer close(rawCh)
		dec := xml.NewDecoder(gz)
		var count int64
		for {
			tok, err := dec.Token()
			if err == io.EOF {
				readerDone <- nil
				return
			}
			if err != nil {
				readerDone <- fmt.Errorf("xml token: %w", err)
				return
			}
			se, ok := tok.(xml.StartElement)
			if !ok || se.Name.Local != elemTag {
				continue
			}
			raw, err := captureElement(dec, se)
			if err != nil {
				readerDone <- fmt.Errorf("capture element: %w", err)
				return
			}
			count++
			if count <= skip {
				continue
			}
			select {
			case rawCh <- raw:
			case <-ctx.Done():
				readerDone <- ctx.Err()
				return
			}
		}
	}()

	var wg sync.WaitGroup
	for i := 0; i < nWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for raw := range rawCh {
				if rec, ok := parseFn(raw); ok {
					select {
					case recordCh <- rec:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(recordCh)
	}()

	batch := make([]T, 0, batchSize)
	var written int64
	for rec := range recordCh {
		batch = append(batch, rec)
		if len(batch) >= batchSize {
			if err := writeFn(ctx, pool, batch); err != nil {
				return fmt.Errorf("write batch: %w", err)
			}
			written += int64(len(batch))
			onProgress(skip + written)
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		if err := writeFn(ctx, pool, batch); err != nil {
			return fmt.Errorf("write final batch: %w", err)
		}
		written += int64(len(batch))
		onProgress(skip + written)
	}

	return <-readerDone
}

// ─────────────────────────────────────────────
// Helpers
// ─────────────────────────────────────────────

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullInt64(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}

func parseInt64(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func parseInt(s string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	return n
}

func parseBool(s string) bool {
	return strings.ToLower(strings.TrimSpace(s)) == "true"
}

func parseReleasedDate(raw string) *time.Time {
	for _, layout := range []string{"2006-01-02", "2006-01", "2006"} {
		if t, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
			return &t
		}
	}
	return nil
}

// withSavepoint executes fn inside a savepoint on tx.
// On fn error, rolls back to the savepoint and logs; on success, releases it.
func withSavepoint(ctx context.Context, tx pgx.Tx, label string, fn func(pgx.Tx) error) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(sp); err != nil {
		sp.Rollback(ctx)
		log.Printf("[importer] skip %s: %v", label, err)
		return nil // don't propagate: caller continues with next record
	}
	return sp.Commit(ctx)
}

// ─────────────────────────────────────────────
// Labels
// ─────────────────────────────────────────────

type labelSubXML struct {
	ID   int64  `xml:"id,attr"`
	Name string `xml:",chardata"`
}

type labelXML struct {
	XMLName     xml.Name `xml:"label"`
	ID          int64    `xml:"id"`
	Name        string   `xml:"name"`
	ContactInfo string   `xml:"contactinfo"`
	Profile     string   `xml:"profile"`
	DataQuality string   `xml:"data_quality"`
	ParentLabel struct {
		ID   int64  `xml:"id,attr"`
		Name string `xml:",chardata"`
	} `xml:"parentLabel"`
	URLs struct {
		List []string `xml:"url"`
	} `xml:"urls"`
	SubLabels struct {
		List []labelSubXML `xml:"label"`
	} `xml:"sublabels"`
}

func parseLabel(raw []byte) (labelXML, bool) {
	var x labelXML
	if err := xml.Unmarshal(raw, &x); err != nil {
		return x, false
	}
	return x, x.ID != 0
}

func doWriteLabel(ctx context.Context, tx pgx.Tx, l labelXML) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO labels (label_id, name, contactinfo, profile, data_quality, parent_label_id)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (label_id) DO UPDATE SET
			name = EXCLUDED.name,
			contactinfo = EXCLUDED.contactinfo,
			profile = EXCLUDED.profile,
			data_quality = EXCLUDED.data_quality,
			parent_label_id = EXCLUDED.parent_label_id`,
		l.ID, l.Name, nullStr(l.ContactInfo), nullStr(l.Profile),
		nullStr(l.DataQuality), nullInt64(l.ParentLabel.ID))
	if err != nil {
		return fmt.Errorf("upsert label: %w", err)
	}
	for i, url := range l.URLs.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO label_urls (label_id, url, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			l.ID, url, i); err != nil {
			return err
		}
	}
	for i, sub := range l.SubLabels.List {
		if sub.Name == "" {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO label_sublabels (label_id, sub_label_id, sub_label_name, seq_no) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			l.ID, nullInt64(sub.ID), sub.Name, i); err != nil {
			return err
		}
	}
	return nil
}

func writeLabels(ctx context.Context, pool *pgxpool.Pool, batch []labelXML) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, l := range batch {
		lCopy := l
		withSavepoint(ctx, tx, fmt.Sprintf("label %d", l.ID), func(sp pgx.Tx) error {
			return doWriteLabel(ctx, sp, lCopy)
		})
	}
	return tx.Commit(ctx)
}

func ImportLabels(ctx context.Context, pool *pgxpool.Pool, gzPath string, skip int64, onProgress func(int64)) error {
	return runEntityPipeline(ctx, gzPath, "label", parseLabel, writeLabels, pool, skip, onProgress)
}

// ─────────────────────────────────────────────
// Artists
// ─────────────────────────────────────────────

type idNameXML struct {
	ID   int64  `xml:"id,attr"`
	Name string `xml:",chardata"`
}

type artistXML struct {
	XMLName        xml.Name `xml:"artist"`
	ID             int64    `xml:"id"`
	Name           string   `xml:"name"`
	RealName       string   `xml:"realname"`
	Profile        string   `xml:"profile"`
	DataQuality    string   `xml:"data_quality"`
	URLs           struct{ List []string    `xml:"url"` } `xml:"urls"`
	NameVariations struct{ List []string    `xml:"name"` } `xml:"namevariations"`
	Aliases        struct{ List []idNameXML `xml:"name"` } `xml:"aliases"`
	Members        struct{ List []idNameXML `xml:"name"` } `xml:"members"`
	Groups         struct{ List []idNameXML `xml:"name"` } `xml:"groups"`
}

func parseArtist(raw []byte) (artistXML, bool) {
	var x artistXML
	if err := xml.Unmarshal(raw, &x); err != nil {
		return x, false
	}
	return x, x.ID != 0
}

func doWriteArtist(ctx context.Context, tx pgx.Tx, a artistXML) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO artists (artist_id, name, realname, profile, data_quality)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (artist_id) DO UPDATE SET
			name = EXCLUDED.name,
			realname = EXCLUDED.realname,
			profile = EXCLUDED.profile,
			data_quality = EXCLUDED.data_quality`,
		a.ID, a.Name, nullStr(a.RealName), nullStr(a.Profile), nullStr(a.DataQuality))
	if err != nil {
		return fmt.Errorf("upsert artist: %w", err)
	}
	for i, url := range a.URLs.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO artist_urls (artist_id, url, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			a.ID, url, i); err != nil {
			return err
		}
	}
	for i, name := range a.NameVariations.List {
		if name == "" {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO artist_name_variations (artist_id, name_variation, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			a.ID, name, i); err != nil {
			return err
		}
	}
	for i, alias := range a.Aliases.List {
		if alias.Name == "" {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO artist_aliases (artist_id, alias_artist_id, alias_name, seq_no) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			a.ID, nullInt64(alias.ID), alias.Name, i); err != nil {
			return err
		}
	}
	for i, m := range a.Members.List {
		if m.Name == "" {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO artist_memberships (artist_id, related_artist_id, related_artist_name, relation_type, seq_no) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
			a.ID, nullInt64(m.ID), m.Name, "group_has_member", i); err != nil {
			return err
		}
	}
	for i, g := range a.Groups.List {
		if g.Name == "" {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO artist_memberships (artist_id, related_artist_id, related_artist_name, relation_type, seq_no) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
			a.ID, nullInt64(g.ID), g.Name, "member_of_group", i); err != nil {
			return err
		}
	}
	return nil
}

func writeArtists(ctx context.Context, pool *pgxpool.Pool, batch []artistXML) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, a := range batch {
		aCopy := a
		withSavepoint(ctx, tx, fmt.Sprintf("artist %d", a.ID), func(sp pgx.Tx) error {
			return doWriteArtist(ctx, sp, aCopy)
		})
	}
	return tx.Commit(ctx)
}

func ImportArtists(ctx context.Context, pool *pgxpool.Pool, gzPath string, skip int64, onProgress func(int64)) error {
	return runEntityPipeline(ctx, gzPath, "artist", parseArtist, writeArtists, pool, skip, onProgress)
}

// ─────────────────────────────────────────────
// Masters
// ─────────────────────────────────────────────

type artistCreditXML struct {
	ID         string `xml:"id"`
	Name       string `xml:"name"`
	ANV        string `xml:"anv"`
	JoinPhrase string `xml:"join"`
}

type videoXML struct {
	Src         string `xml:"src,attr"`
	Duration    string `xml:"duration,attr"`
	Embed       string `xml:"embed,attr"`
	Title       string `xml:"title"`
	Description string `xml:"description"`
}

type masterXML struct {
	XMLName     xml.Name `xml:"master"`
	ID          int64    `xml:"id,attr"`
	MainRelease string   `xml:"main_release"`
	Title       string   `xml:"title"`
	Year        string   `xml:"year"`
	DataQuality string   `xml:"data_quality"`
	Genres      struct{ List []string         `xml:"genre"` } `xml:"genres"`
	Styles      struct{ List []string         `xml:"style"` } `xml:"styles"`
	Artists     struct{ List []artistCreditXML `xml:"artist"` } `xml:"artists"`
	Videos      struct{ List []videoXML        `xml:"video"` } `xml:"videos"`
}

func parseMaster(raw []byte) (masterXML, bool) {
	var x masterXML
	if err := xml.Unmarshal(raw, &x); err != nil {
		return x, false
	}
	return x, x.ID != 0
}

func doWriteMaster(ctx context.Context, tx pgx.Tx, m masterXML) error {
	mainRelease := nullInt64(parseInt64(m.MainRelease))
	year := nullInt64(int64(parseInt(m.Year)))
	_, err := tx.Exec(ctx, `
		INSERT INTO masters (master_id, main_release_id, title, year, data_quality)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (master_id) DO UPDATE SET
			main_release_id = EXCLUDED.main_release_id,
			title = EXCLUDED.title,
			year = EXCLUDED.year,
			data_quality = EXCLUDED.data_quality`,
		m.ID, mainRelease, m.Title, year, nullStr(m.DataQuality))
	if err != nil {
		return fmt.Errorf("upsert master: %w", err)
	}
	for i, g := range m.Genres.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO master_genres (master_id, genre, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			m.ID, g, i); err != nil {
			return err
		}
	}
	for i, s := range m.Styles.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO master_styles (master_id, style, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			m.ID, s, i); err != nil {
			return err
		}
	}
	for i, a := range m.Artists.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO master_artist_credits (master_id, artist_id, artist_name, anv, join_phrase, seq_no) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
			m.ID, nullInt64(parseInt64(a.ID)), a.Name, nullStr(a.ANV), nullStr(a.JoinPhrase), i); err != nil {
			return err
		}
	}
	for i, v := range m.Videos.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO master_videos (master_id, src, duration_seconds, title, description, embed, seq_no) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			m.ID, v.Src, nullInt64(parseInt64(v.Duration)), nullStr(v.Title), nullStr(v.Description), parseBool(v.Embed), i); err != nil {
			return err
		}
	}
	return nil
}

func writeMasters(ctx context.Context, pool *pgxpool.Pool, batch []masterXML) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, m := range batch {
		mCopy := m
		withSavepoint(ctx, tx, fmt.Sprintf("master %d", m.ID), func(sp pgx.Tx) error {
			return doWriteMaster(ctx, sp, mCopy)
		})
	}
	return tx.Commit(ctx)
}

func ImportMasters(ctx context.Context, pool *pgxpool.Pool, gzPath string, skip int64, onProgress func(int64)) error {
	return runEntityPipeline(ctx, gzPath, "master", parseMaster, writeMasters, pool, skip, onProgress)
}

// ─────────────────────────────────────────────
// Releases
// ─────────────────────────────────────────────

type releaseLabelXML struct {
	ID    string `xml:"id,attr"`
	Name  string `xml:"name,attr"`
	CatNo string `xml:"catno,attr"`
}

type extraArtistCreditXML struct {
	ID     string `xml:"id"`
	Name   string `xml:"name"`
	ANV    string `xml:"anv"`
	Role   string `xml:"role"`
	Tracks string `xml:"tracks"`
}

type releaseFormatXML struct {
	Name         string `xml:"name,attr"`
	Qty          string `xml:"qty,attr"`
	Text         string `xml:"text,attr"`
	Descriptions struct {
		List []string `xml:"description"`
	} `xml:"descriptions"`
}

type identifierXML struct {
	Type        string `xml:"type,attr"`
	Value       string `xml:"value,attr"`
	Description string `xml:"description,attr"`
}

type companyXML struct {
	ID             string `xml:"id"`
	Name           string `xml:"name"`
	EntityType     string `xml:"entity_type"`
	EntityTypeName string `xml:"entity_type_name"`
	CatNo          string `xml:"catno"`
}

type trackXML struct {
	Position     string   `xml:"position"`
	Title        string   `xml:"title"`
	Duration     string   `xml:"duration"`
	Artists      struct{ List []artistCreditXML      `xml:"artist"` } `xml:"artists"`
	ExtraArtists struct{ List []extraArtistCreditXML `xml:"artist"` } `xml:"extraartists"`
}

type releaseXML struct {
	XMLName  xml.Name `xml:"release"`
	ID       int64    `xml:"id,attr"`
	MasterID struct {
		ID            string `xml:",chardata"`
		IsMainRelease string `xml:"is_main_release,attr"`
	} `xml:"master_id"`
	Title        string `xml:"title"`
	Country      string `xml:"country"`
	Released     string `xml:"released"`
	Notes        string `xml:"notes"`
	DataQuality  string `xml:"data_quality"`
	Genres       struct{ List []string              `xml:"genre"` } `xml:"genres"`
	Styles       struct{ List []string              `xml:"style"` } `xml:"styles"`
	Labels       struct{ List []releaseLabelXML     `xml:"label"` } `xml:"labels"`
	Artists      struct{ List []artistCreditXML     `xml:"artist"` } `xml:"artists"`
	ExtraArtists struct{ List []extraArtistCreditXML `xml:"artist"` } `xml:"extraartists"`
	Formats      struct{ List []releaseFormatXML    `xml:"format"` } `xml:"formats"`
	Identifiers  struct{ List []identifierXML       `xml:"identifier"` } `xml:"identifiers"`
	Companies    struct{ List []companyXML          `xml:"company"` } `xml:"companies"`
	Videos       struct{ List []videoXML            `xml:"video"` } `xml:"videos"`
	TrackList    struct{ List []trackXML            `xml:"track"` } `xml:"tracklist"`
}

func parseRelease(raw []byte) (releaseXML, bool) {
	var x releaseXML
	if err := xml.Unmarshal(raw, &x); err != nil {
		return x, false
	}
	return x, x.ID != 0
}

func doWriteRelease(ctx context.Context, tx pgx.Tx, r releaseXML) error {
	masterID := nullInt64(parseInt64(r.MasterID.ID))
	isMain := r.MasterID.IsMainRelease == "true"
	relDate := parseReleasedDate(r.Released)

	_, err := tx.Exec(ctx, `
		INSERT INTO releases (release_id, master_id, master_is_main_release, title, country, released_raw, released_date, notes, data_quality)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (release_id) DO UPDATE SET
			master_id = EXCLUDED.master_id,
			master_is_main_release = EXCLUDED.master_is_main_release,
			title = EXCLUDED.title,
			country = EXCLUDED.country,
			released_raw = EXCLUDED.released_raw,
			released_date = EXCLUDED.released_date,
			notes = EXCLUDED.notes,
			data_quality = EXCLUDED.data_quality`,
		r.ID, masterID, isMain, r.Title, nullStr(r.Country),
		nullStr(r.Released), relDate, nullStr(r.Notes), nullStr(r.DataQuality))
	if err != nil {
		return fmt.Errorf("upsert release: %w", err)
	}

	for i, g := range r.Genres.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO release_genres (release_id, genre, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			r.ID, g, i); err != nil {
			return err
		}
	}
	for i, s := range r.Styles.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO release_styles (release_id, style, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			r.ID, s, i); err != nil {
			return err
		}
	}
	for i, l := range r.Labels.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO release_labels (release_id, label_id, label_name, catno, seq_no) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
			r.ID, nullInt64(parseInt64(l.ID)), l.Name, nullStr(l.CatNo), i); err != nil {
			return err
		}
	}
	for i, a := range r.Artists.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO release_artist_credits (release_id, artist_id, artist_name, anv, join_phrase, seq_no) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
			r.ID, nullInt64(parseInt64(a.ID)), a.Name, nullStr(a.ANV), nullStr(a.JoinPhrase), i); err != nil {
			return err
		}
	}
	for i, a := range r.ExtraArtists.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO release_extraartist_credits (release_id, artist_id, artist_name, anv, role_raw, tracks_raw, seq_no) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			r.ID, nullInt64(parseInt64(a.ID)), a.Name, nullStr(a.ANV), a.Role, nullStr(a.Tracks), i); err != nil {
			return err
		}
	}
	for i, f := range r.Formats.List {
		qty := nullInt64(int64(parseInt(f.Qty)))
		var fmtID int64
		err := tx.QueryRow(ctx,
			`INSERT INTO release_formats (release_id, name, qty, text_desc, seq_no) VALUES ($1, $2, $3, $4, $5) RETURNING release_format_id`,
			r.ID, f.Name, qty, nullStr(f.Text), i).Scan(&fmtID)
		if err != nil {
			continue
		}
		for j, d := range f.Descriptions.List {
			tx.Exec(ctx,
				`INSERT INTO release_format_descriptions (release_format_id, description, seq_no) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
				fmtID, d, j)
		}
	}
	for i, id := range r.Identifiers.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO release_identifiers (release_id, identifier_type, description, value, seq_no) VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
			r.ID, id.Type, nullStr(id.Description), id.Value, i); err != nil {
			return err
		}
	}
	for i, c := range r.Companies.List {
		if _, err := tx.Exec(ctx,
			`INSERT INTO release_companies (release_id, company_id, company_name, entity_type_code, entity_type_name, catno, seq_no) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`,
			r.ID, nullInt64(parseInt64(c.ID)), c.Name, nullInt64(parseInt64(c.EntityType)), c.EntityTypeName, nullStr(c.CatNo), i); err != nil {
			return err
		}
	}
	for i, v := range r.Videos.List {
		tx.Exec(ctx,
			`INSERT INTO release_videos (release_id, src, duration_seconds, title, description, embed, seq_no) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			r.ID, v.Src, nullInt64(parseInt64(v.Duration)), nullStr(v.Title), nullStr(v.Description), parseBool(v.Embed), i)
	}
	for i, t := range r.TrackList.List {
		var trackID int64
		err := tx.QueryRow(ctx,
			`INSERT INTO tracks (release_id, parent_track_id, position_raw, title, duration_raw, track_type, seq_no) VALUES ($1, NULL, $2, $3, $4, NULL, $5) RETURNING track_id`,
			r.ID, nullStr(t.Position), t.Title, nullStr(t.Duration), i).Scan(&trackID)
		if err != nil {
			continue
		}
		for j, a := range t.Artists.List {
			tx.Exec(ctx,
				`INSERT INTO track_artist_credits (track_id, artist_id, artist_name, anv, join_phrase, seq_no) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
				trackID, nullInt64(parseInt64(a.ID)), a.Name, nullStr(a.ANV), nullStr(a.JoinPhrase), j)
		}
		for j, a := range t.ExtraArtists.List {
			tx.Exec(ctx,
				`INSERT INTO track_extraartist_credits (track_id, artist_id, artist_name, anv, role_raw, seq_no) VALUES ($1, $2, $3, $4, $5, $6)`,
				trackID, nullInt64(parseInt64(a.ID)), a.Name, nullStr(a.ANV), a.Role, j)
		}
	}
	return nil
}

func writeReleases(ctx context.Context, pool *pgxpool.Pool, batch []releaseXML) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, r := range batch {
		rCopy := r
		withSavepoint(ctx, tx, fmt.Sprintf("release %d", r.ID), func(sp pgx.Tx) error {
			return doWriteRelease(ctx, sp, rCopy)
		})
	}
	return tx.Commit(ctx)
}

func ImportReleases(ctx context.Context, pool *pgxpool.Pool, gzPath string, skip int64, onProgress func(int64)) error {
	return runEntityPipeline(ctx, gzPath, "release", parseRelease, writeReleases, pool, skip, onProgress)
}
