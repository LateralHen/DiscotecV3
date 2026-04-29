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
