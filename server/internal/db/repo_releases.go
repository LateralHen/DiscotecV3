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
