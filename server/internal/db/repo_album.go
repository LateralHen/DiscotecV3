package db

import (
	"context"
	"fmt"
	"strings"
)

// ─── Album_Dettagli + tabelle satellite ───────────────────────────────────────

// UpsertAlbumCompleto salva un album intero (root + tutte le satellite) in un'unica
// transazione atomica. Strategia: UPSERT sulla riga root, poi DELETE + INSERT su ogni
// tabella satellite (più semplice e sicuro di upsert su chiavi composite).
// Usato tipicamente dopo un lookup Discogs API.
func UpsertAlbumCompleto(ctx context.Context, a AlbumCompleto) error {
	tx, err := Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("UpsertAlbumCompleto: Begin: %w", err)
	}
	// Rollback is a no-op after Commit.
	defer tx.Rollback(ctx) //nolint:errcheck

	rid := a.ReleaseID

	// 1. Root: Album_Dettagli
	_, err = tx.Exec(ctx, `
		INSERT INTO Album_Dettagli (release_id, master_id, titolo, paese, data_uscita, note)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (release_id) DO UPDATE
			SET master_id   = EXCLUDED.master_id,
			    titolo      = EXCLUDED.titolo,
			    paese       = EXCLUDED.paese,
			    data_uscita = EXCLUDED.data_uscita,
			    note        = EXCLUDED.note
	`, rid, a.MasterID, a.Titolo, a.Paese, a.DataUscita, a.Note)
	if err != nil {
		return fmt.Errorf("UpsertAlbumCompleto: upsert Album_Dettagli: %w", err)
	}

	// 2. Pulisci le satellite (il CASCADE non aiuta qui: stiamo sostituendo i dati,
	//    non cancellando il release).
	satellite := []string{
		"Album_Generi", "Album_Stili", "Album_Supporti",
		"Album_Codici", "Album_Etichette", "Album_Tracce", "Link_Album_Artisti",
	}
	for _, tbl := range satellite {
		if _, err = tx.Exec(ctx, "DELETE FROM "+tbl+" WHERE release_id = $1", rid); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: delete %s: %w", tbl, err)
		}
	}

	// 3. Reinserisci ogni satellite.

	for i, g := range a.Generi {
		if _, err = tx.Exec(ctx,
			`INSERT INTO Album_Generi (release_id, genere, seq_no) VALUES ($1,$2,$3)`,
			rid, g.Genere, i+1); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: insert Album_Generi[%d]: %w", i, err)
		}
	}

	for i, s := range a.Stili {
		if _, err = tx.Exec(ctx,
			`INSERT INTO Album_Stili (release_id, stile, seq_no) VALUES ($1,$2,$3)`,
			rid, s.Stile, i+1); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: insert Album_Stili[%d]: %w", i, err)
		}
	}

	for _, sup := range a.Supporti {
		if _, err = tx.Exec(ctx,
			`INSERT INTO Album_Supporti (release_id, formato, qta, desc_extra) VALUES ($1,$2,$3,$4)`,
			rid, sup.Formato, sup.Qta, sup.DescExtra); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: insert Album_Supporti: %w", err)
		}
	}

	for _, c := range a.Codici {
		if _, err = tx.Exec(ctx,
			`INSERT INTO Album_Codici (release_id, tipo, valore) VALUES ($1,$2,$3)`,
			rid, c.Tipo, c.Valore); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: insert Album_Codici: %w", err)
		}
	}

	for _, e := range a.Etichette {
		if _, err = tx.Exec(ctx,
			`INSERT INTO Album_Etichette (release_id, label_name, catno) VALUES ($1,$2,$3)`,
			rid, e.LabelName, e.CatNo); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: insert Album_Etichette: %w", err)
		}
	}

	for i, t := range a.Tracce {
		seqNo := i + 1
		if _, err = tx.Exec(ctx,
			`INSERT INTO Album_Tracce (release_id, posizione, titolo, durata, seq_no)
			 VALUES ($1,$2,$3,$4,$5)`,
			rid, t.Posizione, t.Titolo, t.Durata, seqNo); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: insert Album_Tracce[%d]: %w", i, err)
		}
	}

	for i, ar := range a.Artisti {
		if _, err = tx.Exec(ctx,
			`INSERT INTO Link_Album_Artisti (release_id, artist_id, artist_name, join_phrase, seq_no)
			 VALUES ($1,$2,$3,$4,$5)`,
			rid, ar.ArtistID, ar.ArtistName, ar.JoinPhrase, i+1); err != nil {
			return fmt.Errorf("UpsertAlbumCompleto: insert Link_Album_Artisti[%d]: %w", i, err)
		}
	}

	return tx.Commit(ctx)
}

// GetAlbumCompleto carica l'album con tutti i suoi dati satellite.
// Usa query separate invece di JOIN per semplicità e leggibilità;
// il connection pool gestisce l'efficienza a livello di connessione.
func GetAlbumCompleto(ctx context.Context, releaseID int64) (AlbumCompleto, error) {
	var a AlbumCompleto

	// Root
	err := Pool.QueryRow(ctx, `
		SELECT release_id, master_id, titolo, paese, data_uscita, note
		FROM Album_Dettagli WHERE release_id = $1
	`, releaseID).Scan(
		&a.ReleaseID, &a.MasterID, &a.Titolo, &a.Paese, &a.DataUscita, &a.Note,
	)
	if err != nil {
		return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto(%d): %w", releaseID, err)
	}

	// Inizializza le slice a []T{} per garantire JSON [] (non null).
	a.Generi = []AlbumGenere{}
	a.Stili = []AlbumStile{}
	a.Supporti = []AlbumSupporto{}
	a.Codici = []AlbumCodice{}
	a.Etichette = []AlbumEtichetta{}
	a.Tracce = []AlbumTraccia{}
	a.Artisti = []LinkAlbumArtista{}

	rid := releaseID

	// Generi
	if rows, err := Pool.Query(ctx,
		`SELECT release_id, genere, seq_no FROM Album_Generi WHERE release_id=$1 ORDER BY seq_no`, rid,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var g AlbumGenere
			if err := rows.Scan(&g.ReleaseID, &g.Genere, &g.SeqNo); err != nil {
				return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto generi scan: %w", err)
			}
			a.Generi = append(a.Generi, g)
		}
	}

	// Stili
	if rows, err := Pool.Query(ctx,
		`SELECT release_id, stile, seq_no FROM Album_Stili WHERE release_id=$1 ORDER BY seq_no`, rid,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var s AlbumStile
			if err := rows.Scan(&s.ReleaseID, &s.Stile, &s.SeqNo); err != nil {
				return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto stili scan: %w", err)
			}
			a.Stili = append(a.Stili, s)
		}
	}

	// Supporti
	if rows, err := Pool.Query(ctx,
		`SELECT supporto_id, release_id, formato, qta, desc_extra FROM Album_Supporti WHERE release_id=$1`, rid,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var s AlbumSupporto
			if err := rows.Scan(&s.SupportoID, &s.ReleaseID, &s.Formato, &s.Qta, &s.DescExtra); err != nil {
				return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto supporti scan: %w", err)
			}
			a.Supporti = append(a.Supporti, s)
		}
	}

	// Codici
	if rows, err := Pool.Query(ctx,
		`SELECT release_id, tipo, valore FROM Album_Codici WHERE release_id=$1`, rid,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var c AlbumCodice
			if err := rows.Scan(&c.ReleaseID, &c.Tipo, &c.Valore); err != nil {
				return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto codici scan: %w", err)
			}
			a.Codici = append(a.Codici, c)
		}
	}

	// Etichette (relazione release↔label)
	if rows, err := Pool.Query(ctx,
		`SELECT release_id, label_name, catno FROM Album_Etichette WHERE release_id=$1`, rid,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var e AlbumEtichetta
			if err := rows.Scan(&e.ReleaseID, &e.LabelName, &e.CatNo); err != nil {
				return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto etichette scan: %w", err)
			}
			a.Etichette = append(a.Etichette, e)
		}
	}

	// Tracce
	if rows, err := Pool.Query(ctx,
		`SELECT track_id, release_id, posizione, titolo, durata, seq_no
		 FROM Album_Tracce WHERE release_id=$1 ORDER BY seq_no NULLS LAST`, rid,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var t AlbumTraccia
			if err := rows.Scan(&t.TrackID, &t.ReleaseID, &t.Posizione, &t.Titolo, &t.Durata, &t.SeqNo); err != nil {
				return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto tracce scan: %w", err)
			}
			a.Tracce = append(a.Tracce, t)
		}
	}

	// Artisti (link table)
	if rows, err := Pool.Query(ctx,
		`SELECT release_id, artist_id, artist_name, join_phrase, seq_no
		 FROM Link_Album_Artisti WHERE release_id=$1 ORDER BY seq_no`, rid,
	); err == nil {
		defer rows.Close()
		for rows.Next() {
			var ar LinkAlbumArtista
			if err := rows.Scan(&ar.ReleaseID, &ar.ArtistID, &ar.ArtistName, &ar.JoinPhrase, &ar.SeqNo); err != nil {
				return AlbumCompleto{}, fmt.Errorf("GetAlbumCompleto artisti scan: %w", err)
			}
			a.Artisti = append(a.Artisti, ar)
		}
	}

	return a, nil
}

// DeleteAlbum cancella un album per release_id.
// Le tabelle satellite vengono rimosse automaticamente grazie a ON DELETE CASCADE.
func DeleteAlbum(ctx context.Context, releaseID int64) error {
	ct, err := Pool.Exec(ctx, `DELETE FROM Album_Dettagli WHERE release_id = $1`, releaseID)
	if err != nil {
		return fmt.Errorf("DeleteAlbum(%d): %w", releaseID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("DeleteAlbum(%d): album non trovato", releaseID)
	}
	return nil
}

// ListAlbum ritorna una lista di Album_Dettagli (senza satellite) applicando
// i filtri opzionali di ListAlbumFiltro. Utile per la griglia principale della UI.
func ListAlbum(ctx context.Context, f ListAlbumFiltro) ([]AlbumDettagli, error) {
	const base = `
		SELECT release_id, master_id, titolo, paese, data_uscita, note
		FROM Album_Dettagli
		WHERE true`

	var (
		conditions []string
		args       []any
		n          = 1
	)

	if f.Titolo != "" {
		conditions = append(conditions, fmt.Sprintf("titolo ILIKE $%d", n))
		args = append(args, "%"+f.Titolo+"%")
		n++
	}
	if f.Paese != "" {
		conditions = append(conditions, fmt.Sprintf("paese = $%d", n))
		args = append(args, f.Paese)
		n++
	}

	q := base
	if len(conditions) > 0 {
		q += " AND " + strings.Join(conditions, " AND ")
	}
	q += " ORDER BY titolo"

	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT $%d OFFSET $%d", n, n+1)
		args = append(args, f.Limit, f.Offset)
	}

	rows, err := Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListAlbum: %w", err)
	}
	defer rows.Close()

	var albums []AlbumDettagli
	for rows.Next() {
		var a AlbumDettagli
		if err := rows.Scan(&a.ReleaseID, &a.MasterID, &a.Titolo, &a.Paese, &a.DataUscita, &a.Note); err != nil {
			return nil, fmt.Errorf("ListAlbum scan: %w", err)
		}
		albums = append(albums, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListAlbum rows: %w", err)
	}
	return albums, nil
}
