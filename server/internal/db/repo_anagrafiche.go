package db

import (
	"context"
	"fmt"
)

// ─── Anagrafica_Artisti ───────────────────────────────────────────────────────

// UpsertArtista inserisce o aggiorna un artista nel registro.
// Usato principalmente dal job di lookup Discogs.
// ON CONFLICT aggiorna tutti i campi tranne la PK.
func UpsertArtista(ctx context.Context, a Artista) error {
	_, err := Pool.Exec(ctx, `
		INSERT INTO Anagrafica_Artisti (artist_id, nome, nome_reale, profilo)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (artist_id) DO UPDATE
			SET nome       = EXCLUDED.nome,
			    nome_reale = EXCLUDED.nome_reale,
			    profilo    = EXCLUDED.profilo
	`, a.ArtistID, a.Nome, a.NomeReale, a.Profilo)
	if err != nil {
		return fmt.Errorf("UpsertArtista(%d): %w", a.ArtistID, err)
	}
	return nil
}

// GetArtista recupera un artista per ID Discogs.
// Ritorna pgx.ErrNoRows (wrappato) se l'ID non esiste.
func GetArtista(ctx context.Context, artistID int64) (Artista, error) {
	var a Artista
	err := Pool.QueryRow(ctx, `
		SELECT artist_id, nome, nome_reale, profilo
		FROM Anagrafica_Artisti
		WHERE artist_id = $1
	`, artistID).Scan(&a.ArtistID, &a.Nome, &a.NomeReale, &a.Profilo)
	if err != nil {
		return Artista{}, fmt.Errorf("GetArtista(%d): %w", artistID, err)
	}
	return a, nil
}

// ListArtisti ritorna tutti gli artisti ordinati per nome.
// Usato per autocomplete e lookup rapido lato UI.
func ListArtisti(ctx context.Context) ([]Artista, error) {
	rows, err := Pool.Query(ctx, `
		SELECT artist_id, nome, nome_reale, profilo
		FROM Anagrafica_Artisti
		ORDER BY nome NULLS LAST
	`)
	if err != nil {
		return nil, fmt.Errorf("ListArtisti: %w", err)
	}
	defer rows.Close()

	var artisti []Artista
	for rows.Next() {
		var a Artista
		if err := rows.Scan(&a.ArtistID, &a.Nome, &a.NomeReale, &a.Profilo); err != nil {
			return nil, fmt.Errorf("ListArtisti scan: %w", err)
		}
		artisti = append(artisti, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListArtisti rows: %w", err)
	}
	return artisti, nil
}

// DeleteArtista elimina un artista per ID.
// Attenzione: fallisce con FK violation se esistono Link_Album_Artisti
// che puntano a questo artista. Cancellare prima i link, oppure usare
// DeleteAlbum (che fa cascade su Link_Album_Artisti).
func DeleteArtista(ctx context.Context, artistID int64) error {
	ct, err := Pool.Exec(ctx, `DELETE FROM Anagrafica_Artisti WHERE artist_id = $1`, artistID)
	if err != nil {
		return fmt.Errorf("DeleteArtista(%d): %w", artistID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("DeleteArtista(%d): artista non trovato", artistID)
	}
	return nil
}

// ─── Anagrafica_Etichette ─────────────────────────────────────────────────────

// UpsertEtichetta inserisce o aggiorna un'etichetta discografica.
func UpsertEtichetta(ctx context.Context, e Etichetta) error {
	_, err := Pool.Exec(ctx, `
		INSERT INTO Anagrafica_Etichette (label_id, nome, info_contatto, profilo)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (label_id) DO UPDATE
			SET nome          = EXCLUDED.nome,
			    info_contatto = EXCLUDED.info_contatto,
			    profilo       = EXCLUDED.profilo
	`, e.LabelID, e.Nome, e.InfoContatto, e.Profilo)
	if err != nil {
		return fmt.Errorf("UpsertEtichetta(%d): %w", e.LabelID, err)
	}
	return nil
}

// GetEtichetta recupera un'etichetta per ID Discogs.
func GetEtichetta(ctx context.Context, labelID int64) (Etichetta, error) {
	var e Etichetta
	err := Pool.QueryRow(ctx, `
		SELECT label_id, nome, info_contatto, profilo
		FROM Anagrafica_Etichette
		WHERE label_id = $1
	`, labelID).Scan(&e.LabelID, &e.Nome, &e.InfoContatto, &e.Profilo)
	if err != nil {
		return Etichetta{}, fmt.Errorf("GetEtichetta(%d): %w", labelID, err)
	}
	return e, nil
}

// ListEtichette ritorna tutte le etichette ordinate per nome.
func ListEtichette(ctx context.Context) ([]Etichetta, error) {
	rows, err := Pool.Query(ctx, `
		SELECT label_id, nome, info_contatto, profilo
		FROM Anagrafica_Etichette
		ORDER BY nome NULLS LAST
	`)
	if err != nil {
		return nil, fmt.Errorf("ListEtichette: %w", err)
	}
	defer rows.Close()

	var etichette []Etichetta
	for rows.Next() {
		var e Etichetta
		if err := rows.Scan(&e.LabelID, &e.Nome, &e.InfoContatto, &e.Profilo); err != nil {
			return nil, fmt.Errorf("ListEtichette scan: %w", err)
		}
		etichette = append(etichette, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListEtichette rows: %w", err)
	}
	return etichette, nil
}

// DeleteEtichetta elimina un'etichetta per ID.
func DeleteEtichetta(ctx context.Context, labelID int64) error {
	ct, err := Pool.Exec(ctx, `DELETE FROM Anagrafica_Etichette WHERE label_id = $1`, labelID)
	if err != nil {
		return fmt.Errorf("DeleteEtichetta(%d): %w", labelID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("DeleteEtichetta(%d): etichetta non trovata", labelID)
	}
	return nil
}
