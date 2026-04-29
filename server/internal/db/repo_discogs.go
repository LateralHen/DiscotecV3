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
