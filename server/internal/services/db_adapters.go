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
