package db

import (
	"context"
	"fmt"
	"strings"
)

// ─── Mappa_Inventario ─────────────────────────────────────────────────────────

// CreateVoceInventario inserisce una nuova voce nell'inventario.
// Ritorna il tmp_id generato dal DB.
func CreateVoceInventario(ctx context.Context, v VoceInventario) (int64, error) {
	var id int64
	err := Pool.QueryRow(ctx, `
		INSERT INTO Mappa_Inventario (
			release_id, prezzo_acquisto, iva, prezzo_vendita,
			giacenza, data_carico, prenotato_da,
			legacy_autore, legacy_esecutore, legacy_genere, distribuzione
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING tmp_id
	`,
		v.ReleaseID, v.PrezzoAcquisto, v.IVA, v.PrezzoVendita,
		v.Giacenza, v.DataCarico, v.PrenotatoDa,
		v.LegacyAutore, v.LegacyEsecutore, v.LegacyGenere, v.Distribuzione,
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("CreateVoceInventario: %w", err)
	}
	return id, nil
}

// GetVoceInventario recupera una voce inventario per PK.
func GetVoceInventario(ctx context.Context, tmpID int64) (VoceInventario, error) {
	var v VoceInventario
	err := Pool.QueryRow(ctx, `
		SELECT tmp_id, release_id, prezzo_acquisto, iva, prezzo_vendita,
		       giacenza, data_carico, prenotato_da,
		       legacy_autore, legacy_esecutore, legacy_genere, distribuzione
		FROM Mappa_Inventario
		WHERE tmp_id = $1
	`, tmpID).Scan(
		&v.TmpID, &v.ReleaseID, &v.PrezzoAcquisto, &v.IVA, &v.PrezzoVendita,
		&v.Giacenza, &v.DataCarico, &v.PrenotatoDa,
		&v.LegacyAutore, &v.LegacyEsecutore, &v.LegacyGenere, &v.Distribuzione,
	)
	if err != nil {
		return VoceInventario{}, fmt.Errorf("GetVoceInventario(%d): %w", tmpID, err)
	}
	return v, nil
}

// UpdateVoceInventario aggiorna tutti i campi modificabili di una voce.
// Il campo tmp_id in v individua la riga da aggiornare.
func UpdateVoceInventario(ctx context.Context, v VoceInventario) error {
	ct, err := Pool.Exec(ctx, `
		UPDATE Mappa_Inventario SET
			release_id       = $1,
			prezzo_acquisto  = $2,
			iva              = $3,
			prezzo_vendita   = $4,
			giacenza         = $5,
			data_carico      = $6,
			prenotato_da     = $7,
			legacy_autore    = $8,
			legacy_esecutore = $9,
			legacy_genere    = $10,
			distribuzione    = $11
		WHERE tmp_id = $12
	`,
		v.ReleaseID, v.PrezzoAcquisto, v.IVA, v.PrezzoVendita,
		v.Giacenza, v.DataCarico, v.PrenotatoDa,
		v.LegacyAutore, v.LegacyEsecutore, v.LegacyGenere, v.Distribuzione,
		v.TmpID,
	)
	if err != nil {
		return fmt.Errorf("UpdateVoceInventario(%d): %w", v.TmpID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("UpdateVoceInventario(%d): voce non trovata", v.TmpID)
	}
	return nil
}

// DeleteVoceInventario rimuove una voce dall'inventario per PK.
func DeleteVoceInventario(ctx context.Context, tmpID int64) error {
	ct, err := Pool.Exec(ctx, `DELETE FROM Mappa_Inventario WHERE tmp_id = $1`, tmpID)
	if err != nil {
		return fmt.Errorf("DeleteVoceInventario(%d): %w", tmpID, err)
	}
	if ct.RowsAffected() == 0 {
		return fmt.Errorf("DeleteVoceInventario(%d): voce non trovata", tmpID)
	}
	return nil
}

// ListInventario ritorna le voci dell'inventario filtrate secondo InventarioFiltro.
// La query viene costruita dinamicamente aggiungendo solo i predicate attivi;
// i valori passati come $N prevengono SQL injection.
func ListInventario(ctx context.Context, f InventarioFiltro) ([]VoceInventario, error) {
	const base = `
		SELECT tmp_id, release_id, prezzo_acquisto, iva, prezzo_vendita,
		       giacenza, data_carico, prenotato_da,
		       legacy_autore, legacy_esecutore, legacy_genere, distribuzione
		FROM Mappa_Inventario
		WHERE true`

	var (
		conditions []string
		args       []any
		n          = 1
	)

	if f.Cliente != "" {
		conditions = append(conditions, fmt.Sprintf("prenotato_da ILIKE $%d", n))
		args = append(args, "%"+f.Cliente+"%")
		n++
	}
	if f.ReleaseID != nil {
		conditions = append(conditions, fmt.Sprintf("release_id = $%d", n))
		args = append(args, *f.ReleaseID)
		n++
	}
	if f.SoloDisponibili {
		conditions = append(conditions, "giacenza > 0")
	}

	q := base
	if len(conditions) > 0 {
		q += " AND " + strings.Join(conditions, " AND ")
	}
	q += " ORDER BY tmp_id"

	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT $%d OFFSET $%d", n, n+1)
		args = append(args, f.Limit, f.Offset)
	}

	rows, err := Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("ListInventario: %w", err)
	}
	defer rows.Close()

	var voci []VoceInventario
	for rows.Next() {
		var v VoceInventario
		if err := rows.Scan(
			&v.TmpID, &v.ReleaseID, &v.PrezzoAcquisto, &v.IVA, &v.PrezzoVendita,
			&v.Giacenza, &v.DataCarico, &v.PrenotatoDa,
			&v.LegacyAutore, &v.LegacyEsecutore, &v.LegacyGenere, &v.Distribuzione,
		); err != nil {
			return nil, fmt.Errorf("ListInventario scan: %w", err)
		}
		voci = append(voci, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("ListInventario rows: %w", err)
	}
	return voci, nil
}
