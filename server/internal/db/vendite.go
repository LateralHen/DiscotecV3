package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ─── Vendite ────────────────────────────────────────────────────────────────

// VenditaInput è una Conferma del pannello Vendita: un prodotto, una quantità.
// Quantità negativa = reso. Prezzo assente = prezzo di vendita della scheda.
type VenditaInput struct {
	Codice         string   `json:"codice"`
	ProdottoID     int64    `json:"prodotto_id"`
	Quantita       int      `json:"quantita"`
	PrezzoUnitario *float64 `json:"prezzo_unitario"`
	RifScontrino   *string  `json:"rif_scontrino"`
	// Forza permette di vendere anche se l'esistenza non basta.
	Forza bool `json:"forza"`
}

type VenditaRiga struct {
	ProdottoID     int64    `json:"prodotto_id"`
	Codice         string   `json:"codice"`
	Marca          *string  `json:"marca"`
	Sigla          *string  `json:"sigla"`
	Titolo         *string  `json:"titolo"`
	Quantita       int      `json:"quantita"`
	PrezzoUnitario *float64 `json:"prezzo_unitario"`
	IVA            *int     `json:"iva"`
}

type Vendita struct {
	ID           int64         `json:"id"`
	DataOra      time.Time     `json:"data_ora"`
	RifScontrino *string       `json:"rif_scontrino"`
	Canale       string        `json:"canale"`
	Righe        []VenditaRiga `json:"righe"`
}

// EsitoMovimento è la risposta di vendite e carichi: il prodotto e la nuova esistenza.
type EsitoMovimento struct {
	ProdottoID int64   `json:"prodotto_id"`
	Codice     string  `json:"codice"`
	Titolo     *string `json:"titolo"`
	Prima      int     `json:"esistenza_prima"`
	Esistenza  int     `json:"esistenza"`
}

// idProdotto trova l'id da prodotto_id o da codice.
func idProdotto(ctx context.Context, q querier, id int64, codice string) (int64, error) {
	if id > 0 {
		return id, nil
	}
	c, err := NormalizzaCodice(codice)
	if err != nil {
		return 0, err
	}
	err = q.QueryRow(ctx, "SELECT id FROM prodotti WHERE codice = $1", c).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNonTrovato
	}
	return id, err
}

// bloccaGiacenza legge (e blocca fino al commit) la giacenza del prodotto,
// creandola a zero se manca.
func bloccaGiacenza(ctx context.Context, tx pgx.Tx, id int64) (esistenza int, prezzo *float64, iva *int, err error) {
	if _, err = tx.Exec(ctx, "INSERT INTO giacenze (prodotto_id) VALUES ($1) ON CONFLICT DO NOTHING", id); err != nil {
		return
	}
	err = tx.QueryRow(ctx, `
		SELECT esistenza, prezzo_vendita::float8, iva FROM giacenze
		WHERE prodotto_id = $1 FOR UPDATE`, id).Scan(&esistenza, &prezzo, &iva)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNonTrovato
	}
	return
}

// RegistraVendita salva la vendita (una riga) e scala l'esistenza, tutto insieme.
func RegistraVendita(ctx context.Context, in VenditaInput) (Vendita, EsitoMovimento, error) {
	if in.Quantita == 0 {
		return Vendita{}, EsitoMovimento{}, errors.New("quantità zero")
	}
	tx, err := GestionalePool.Begin(ctx)
	if err != nil {
		return Vendita{}, EsitoMovimento{}, err
	}
	defer tx.Rollback(ctx)

	pid, err := idProdotto(ctx, tx, in.ProdottoID, in.Codice)
	if err != nil {
		return Vendita{}, EsitoMovimento{}, err
	}
	esistenza, prezzo, iva, err := bloccaGiacenza(ctx, tx, pid)
	if err != nil {
		return Vendita{}, EsitoMovimento{}, err
	}
	if in.Quantita > 0 && esistenza < in.Quantita && !in.Forza {
		return Vendita{}, EsitoMovimento{}, fmt.Errorf("%w: disponibili %d, richiesti %d", ErrEsistenzaInsufficiente, esistenza, in.Quantita)
	}
	if in.PrezzoUnitario != nil {
		prezzo = in.PrezzoUnitario
	}

	var v Vendita
	err = tx.QueryRow(ctx, `
		INSERT INTO vendite (rif_scontrino) VALUES ($1)
		RETURNING id, data_ora, rif_scontrino, canale`, pulisci(in.RifScontrino)).
		Scan(&v.ID, &v.DataOra, &v.RifScontrino, &v.Canale)
	if err != nil {
		return Vendita{}, EsitoMovimento{}, fmt.Errorf("vendita: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO vendita_righe (vendita_id, prodotto_id, quantita, prezzo_unitario, iva)
		VALUES ($1, $2, $3, $4, $5)`, v.ID, pid, in.Quantita, prezzo, iva); err != nil {
		return Vendita{}, EsitoMovimento{}, fmt.Errorf("riga vendita: %w", err)
	}

	esito := EsitoMovimento{ProdottoID: pid, Prima: esistenza}
	if err := tx.QueryRow(ctx, `
		UPDATE giacenze SET esistenza = esistenza - $2, aggiornato_il = now()
		WHERE prodotto_id = $1 RETURNING esistenza`, pid, in.Quantita).Scan(&esito.Esistenza); err != nil {
		return Vendita{}, EsitoMovimento{}, fmt.Errorf("esistenza: %w", err)
	}
	if err := tx.QueryRow(ctx, "SELECT codice, titolo FROM prodotti WHERE id = $1", pid).Scan(&esito.Codice, &esito.Titolo); err != nil {
		return Vendita{}, EsitoMovimento{}, err
	}
	righe, err := righeVendite(ctx, tx, []int64{v.ID})
	if err != nil {
		return Vendita{}, EsitoMovimento{}, err
	}
	v.Righe = righe[v.ID]
	return v, esito, tx.Commit(ctx)
}

// ElencoVendite ritorna le vendite con data_ora in [dal, al), più recenti prima.
func ElencoVendite(ctx context.Context, dal, al time.Time) ([]Vendita, error) {
	rows, err := GestionalePool.Query(ctx, `
		SELECT id, data_ora, rif_scontrino, canale FROM vendite
		WHERE data_ora >= $1 AND data_ora < $2
		ORDER BY data_ora DESC, id DESC`, dal, al)
	if err != nil {
		return nil, err
	}
	vendite := []Vendita{}
	var ids []int64
	for rows.Next() {
		var v Vendita
		if err := rows.Scan(&v.ID, &v.DataOra, &v.RifScontrino, &v.Canale); err != nil {
			rows.Close()
			return nil, err
		}
		vendite = append(vendite, v)
		ids = append(ids, v.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	righe, err := righeVendite(ctx, GestionalePool, ids)
	if err != nil {
		return nil, err
	}
	for i := range vendite {
		vendite[i].Righe = righe[vendite[i].ID]
	}
	return vendite, nil
}

func righeVendite(ctx context.Context, q querier, ids []int64) (map[int64][]VenditaRiga, error) {
	out := map[int64][]VenditaRiga{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT r.vendita_id, r.prodotto_id, p.codice, e.nome, p.sigla, p.titolo,
		       r.quantita, r.prezzo_unitario::float8, r.iva
		FROM vendita_righe r
		JOIN prodotti p ON p.id = r.prodotto_id
		LEFT JOIN etichette e ON e.id = p.etichetta_id
		WHERE r.vendita_id = ANY($1)
		ORDER BY r.id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var vid int64
		var r VenditaRiga
		if err := rows.Scan(&vid, &r.ProdottoID, &r.Codice, &r.Marca, &r.Sigla, &r.Titolo,
			&r.Quantita, &r.PrezzoUnitario, &r.IVA); err != nil {
			return nil, err
		}
		out[vid] = append(out[vid], r)
	}
	return out, rows.Err()
}

// ─── Carico ─────────────────────────────────────────────────────────────────

// CaricoInput è un carico di magazzino dalla schermata Carico.
type CaricoInput struct {
	Codice     string  `json:"codice"`
	ProdottoID int64   `json:"prodotto_id"`
	Quantita   int     `json:"quantita"`
	Note       *string `json:"note"`
}

// RegistraCarico aumenta l'esistenza del prodotto. ErrNonTrovato se il codice
// non esiste: il client propone allora di creare una nuova scheda.
func RegistraCarico(ctx context.Context, in CaricoInput) (EsitoMovimento, error) {
	if in.Quantita <= 0 {
		return EsitoMovimento{}, errors.New("la quantità caricata deve essere maggiore di zero")
	}
	tx, err := GestionalePool.Begin(ctx)
	if err != nil {
		return EsitoMovimento{}, err
	}
	defer tx.Rollback(ctx)

	pid, err := idProdotto(ctx, tx, in.ProdottoID, in.Codice)
	if err != nil {
		return EsitoMovimento{}, err
	}
	esistenza, _, _, err := bloccaGiacenza(ctx, tx, pid)
	if err != nil {
		return EsitoMovimento{}, err
	}
	esito := EsitoMovimento{ProdottoID: pid, Prima: esistenza}
	if err := tx.QueryRow(ctx, `
		UPDATE giacenze SET esistenza = esistenza + $2, aggiornato_il = now()
		WHERE prodotto_id = $1 RETURNING esistenza`, pid, in.Quantita).Scan(&esito.Esistenza); err != nil {
		return EsitoMovimento{}, err
	}
	if err := tx.QueryRow(ctx, "SELECT codice, titolo FROM prodotti WHERE id = $1", pid).Scan(&esito.Codice, &esito.Titolo); err != nil {
		return EsitoMovimento{}, err
	}
	return esito, tx.Commit(ctx)
}

// ─── Prenotazioni ───────────────────────────────────────────────────────────

type Prenotazione struct {
	ID         int64     `json:"id"`
	ProdottoID int64     `json:"prodotto_id"`
	Cliente    string    `json:"cliente"`
	Data       time.Time `json:"data"`
	Note       *string   `json:"note"`
}

func ElencoPrenotazioni(ctx context.Context, prodottoID int64) ([]Prenotazione, error) {
	rows, err := GestionalePool.Query(ctx, `
		SELECT id, prodotto_id, cliente, data, note FROM prenotazioni
		WHERE prodotto_id = $1 ORDER BY data, id`, prodottoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Prenotazione{}
	for rows.Next() {
		var p Prenotazione
		if err := rows.Scan(&p.ID, &p.ProdottoID, &p.Cliente, &p.Data, &p.Note); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func CreaPrenotazione(ctx context.Context, p Prenotazione) (Prenotazione, error) {
	cliente := pulisci(&p.Cliente)
	if cliente == nil {
		return p, errors.New("cliente mancante")
	}
	err := GestionalePool.QueryRow(ctx, `
		INSERT INTO prenotazioni (prodotto_id, cliente, note) VALUES ($1, $2, $3)
		RETURNING id, prodotto_id, cliente, data, note`, p.ProdottoID, *cliente, pulisci(p.Note)).
		Scan(&p.ID, &p.ProdottoID, &p.Cliente, &p.Data, &p.Note)
	return p, err
}

func CancellaPrenotazione(ctx context.Context, id int64) error {
	ct, err := GestionalePool.Exec(ctx, "DELETE FROM prenotazioni WHERE id = $1", id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNonTrovato
	}
	return nil
}
