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
