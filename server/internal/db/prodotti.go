package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNonTrovato             = errors.New("non trovato")
	ErrCodiceEsistente        = errors.New("esiste già un prodotto con questo codice")
	ErrEsistenzaInsufficiente = errors.New("esistenza insufficiente")
	ErrProdottoConVendite     = errors.New("il prodotto ha delle vendite registrate e non può essere cancellato")
)

// querier è soddisfatto sia dal pool sia da una transazione.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// EnsureSchema crea le tabelle del gestionale V3 se mancano.
func EnsureSchema(ctx context.Context) error {
	if _, err := GestionalePool.Exec(ctx, SchemaGestionale); err != nil {
		return fmt.Errorf("EnsureSchema: %w", err)
	}
	return nil
}

// ─── Modelli ────────────────────────────────────────────────────────────────

// ArtistaRuolo è un artista di un prodotto con il suo ruolo
// (autore, esecutore, compositore, direttore, orchestra, solista, …).
type ArtistaRuolo struct {
	Nome  string `json:"nome"`
	Ruolo string `json:"ruolo"`
}

// Prodotto è la scheda completa: catalogo + giacenza.
// Marca, Formato e Genere sono i nomi presi dalle anagrafiche; Autore ed
// Esecutore sono il riassunto degli artisti, come nella scheda della V2.
type Prodotto struct {
	ID               int64          `json:"id"`
	Codice           string         `json:"codice"`
	Titolo           *string        `json:"titolo"`
	Marca            *string        `json:"marca"`
	Sigla            *string        `json:"sigla"`
	Formato          *string        `json:"formato"`
	QuantitaSupporti int            `json:"quantita_supporti"`
	Genere           *string        `json:"genere"`
	DataDisco        *string        `json:"data_disco"`
	DataUscita       *string        `json:"data_uscita"`
	Distribuzione    *string        `json:"distribuzione"`
	Collocazione     *string        `json:"collocazione"`
	Scorta           *int           `json:"scorta"`
	SegnoCliente     *string        `json:"segno_cliente"`
	MBReleaseID      *string        `json:"mb_release_id"`
	DiscogsReleaseID *int64         `json:"discogs_release_id"`
	StatoMB          string         `json:"stato_mb"`
	Artisti          []ArtistaRuolo `json:"artisti"`
	Autore           string         `json:"autore"`
	Esecutore        string         `json:"esecutore"`
	Esistenza        int            `json:"esistenza"`
	PrezzoAcquisto   *float64       `json:"prezzo_acquisto"`
	PrezzoVendita    *float64       `json:"prezzo_vendita"`
	IVA              *int           `json:"iva"`
	CreatoIl         time.Time      `json:"creato_il"`
	AggiornatoIl     time.Time      `json:"aggiornato_il"`
}

// ProdottoRiga è una riga dell'elenco (colonne dell'Elenco articoli della V2).
type ProdottoRiga struct {
	ID            int64    `json:"id"`
	Codice        string   `json:"codice"`
	Marca         *string  `json:"marca"`
	Sigla         *string  `json:"sigla"`
	Autore        *string  `json:"autore"`
	Titolo        *string  `json:"titolo"`
	Esistenza     int      `json:"esistenza"`
	PrezzoVendita *float64 `json:"prezzo_vendita"`
}

// ProdottoInput sono i dati inviati dal client per creare o modificare una scheda.
// Nella modifica tutti i campi vengono sovrascritti (un campo assente diventa vuoto),
// tranne Artisti: se assente (null) restano quelli già salvati, se [] vengono tolti.
type ProdottoInput struct {
	Codice           *string        `json:"codice"` // creazione: vuoto = genera un codice interno
	Titolo           *string        `json:"titolo"`
	Marca            *string        `json:"marca"`
	Sigla            *string        `json:"sigla"`
	Formato          *string        `json:"formato"`
	QuantitaSupporti *int           `json:"quantita_supporti"`
	Genere           *string        `json:"genere"`
	DataDisco        *string        `json:"data_disco"`
	DataUscita       *string        `json:"data_uscita"`
	Distribuzione    *string        `json:"distribuzione"`
	Collocazione     *string        `json:"collocazione"`
	Scorta           *int           `json:"scorta"`
	SegnoCliente     *string        `json:"segno_cliente"`
	MBReleaseID      *string        `json:"mb_release_id"`
	DiscogsReleaseID *int64         `json:"discogs_release_id"`
	StatoMB          *string        `json:"stato_mb"`
	Artisti          []ArtistaRuolo `json:"artisti"`
	Esistenza        *int           `json:"esistenza"`
	PrezzoAcquisto   *float64       `json:"prezzo_acquisto"`
	PrezzoVendita    *float64       `json:"prezzo_vendita"`
	IVA              *int           `json:"iva"`
}

// ─── Lettura ────────────────────────────────────────────────────────────────

const selectProdotto = `
	SELECT p.id, p.codice, p.titolo, e.nome, p.sigla, f.nome, p.quantita_supporti, g.nome,
	       p.data_disco, p.data_uscita, p.distribuzione, p.collocazione, p.scorta, p.segno_cliente,
	       p.mb_release_id::text, p.discogs_release_id, p.stato_mb,
	       coalesce(gi.esistenza, 0), gi.prezzo_acquisto::float8, gi.prezzo_vendita::float8, gi.iva,
	       p.creato_il, p.aggiornato_il
	FROM prodotti p
	LEFT JOIN etichette e ON e.id = p.etichetta_id
	LEFT JOIN formati   f ON f.id = p.formato_id
	LEFT JOIN generi    g ON g.id = p.genere_id
	LEFT JOIN giacenze gi ON gi.prodotto_id = p.id`

func scanProdotto(row pgx.Row) (Prodotto, error) {
	var p Prodotto
	err := row.Scan(&p.ID, &p.Codice, &p.Titolo, &p.Marca, &p.Sigla, &p.Formato, &p.QuantitaSupporti, &p.Genere,
		&p.DataDisco, &p.DataUscita, &p.Distribuzione, &p.Collocazione, &p.Scorta, &p.SegnoCliente,
		&p.MBReleaseID, &p.DiscogsReleaseID, &p.StatoMB,
		&p.Esistenza, &p.PrezzoAcquisto, &p.PrezzoVendita, &p.IVA,
		&p.CreatoIl, &p.AggiornatoIl)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNonTrovato
	}
	return p, err
}

func caricaArtisti(ctx context.Context, q querier, p *Prodotto) error {
	rows, err := q.Query(ctx, `
		SELECT a.nome, pa.ruolo
		FROM prodotto_artisti pa
		JOIN artisti a ON a.id = pa.artista_id
		WHERE pa.prodotto_id = $1
		ORDER BY pa.posizione, pa.ruolo, a.nome`, p.ID)
	if err != nil {
		return err
	}
	defer rows.Close()

	p.Artisti = []ArtistaRuolo{}
	var autori, esecutori []string
	for rows.Next() {
		var ar ArtistaRuolo
		if err := rows.Scan(&ar.Nome, &ar.Ruolo); err != nil {
			return err
		}
		p.Artisti = append(p.Artisti, ar)
		if ar.Ruolo == "autore" || ar.Ruolo == "compositore" {
			autori = append(autori, ar.Nome)
		} else {
			esecutori = append(esecutori, ar.Nome)
		}
	}
	p.Autore = strings.Join(autori, ", ")
	p.Esecutore = strings.Join(esecutori, ", ")
	return rows.Err()
}

func getProdotto(ctx context.Context, q querier, where string, arg any) (Prodotto, error) {
	p, err := scanProdotto(q.QueryRow(ctx, selectProdotto+" WHERE "+where, arg))
	if err != nil {
		return p, err
	}
	if err := caricaArtisti(ctx, q, &p); err != nil {
		return p, fmt.Errorf("artisti del prodotto %d: %w", p.ID, err)
	}
	return p, nil
}

// GetProdotto ritorna la scheda completa per id.
func GetProdotto(ctx context.Context, id int64) (Prodotto, error) {
	return getProdotto(ctx, GestionalePool, "p.id = $1", id)
}

// GetProdottoPerCodice ritorna la scheda completa per codice (normalizzato).
func GetProdottoPerCodice(ctx context.Context, codice string) (Prodotto, error) {
	c, err := NormalizzaCodice(codice)
	if err != nil {
		return Prodotto{}, err
	}
	return getProdotto(ctx, GestionalePool, "p.codice = $1", c)
}

const selectRiga = `
	SELECT p.id, p.codice, e.nome, p.sigla,
	       (SELECT string_agg(a.nome, ', ' ORDER BY pa.posizione, a.nome)
	          FROM prodotto_artisti pa JOIN artisti a ON a.id = pa.artista_id
	         WHERE pa.prodotto_id = p.id AND pa.ruolo IN ('autore', 'compositore')),
	       p.titolo, coalesce(gi.esistenza, 0), gi.prezzo_vendita::float8
	FROM prodotti p
	LEFT JOIN etichette e ON e.id = p.etichetta_id
	LEFT JOIN giacenze gi ON gi.prodotto_id = p.id`

func scanRighe(rows pgx.Rows) ([]ProdottoRiga, error) {
	defer rows.Close()
	out := []ProdottoRiga{}
	for rows.Next() {
		var r ProdottoRiga
		if err := rows.Scan(&r.ID, &r.Codice, &r.Marca, &r.Sigla, &r.Autore, &r.Titolo, &r.Esistenza, &r.PrezzoVendita); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ElencoDaCodice ritorna fino a limit prodotti con codice >= da, in ordine di
// codice: è l'"Elenco articoli" aperto dalla Richiesta codice della V2.
// Per la pagina successiva si passa come da il codice dell'ultima riga + "0".
func ElencoDaCodice(ctx context.Context, da string, limit int) ([]ProdottoRiga, error) {
	if da != "" {
		if c, err := NormalizzaCodice(da); err == nil {
			da = c
		}
	}
	rows, err := GestionalePool.Query(ctx, selectRiga+" WHERE p.codice >= $1 ORDER BY p.codice LIMIT $2", da, limite(limit))
	if err != nil {
		return nil, fmt.Errorf("ElencoDaCodice: %w", err)
	}
	return scanRighe(rows)
}

// Campi su cui si può cercare (Ricerca della V2). Il valore è la condizione SQL con $1.
var campiRicerca = map[string]string{
	"codice":        "p.codice LIKE '%' || $1 || '%'",
	"titolo":        "p.titolo ILIKE '%' || $1 || '%'",
	"marca":         "e.nome ILIKE '%' || $1 || '%'",
	"sigla":         "p.sigla ILIKE '%' || $1 || '%'",
	"genere":        "EXISTS (SELECT 1 FROM generi x WHERE x.id = p.genere_id AND x.nome ILIKE $1)",
	"formato":       "EXISTS (SELECT 1 FROM formati x WHERE x.id = p.formato_id AND x.nome ILIKE $1)",
	"distribuzione": "p.distribuzione ILIKE '%' || $1 || '%'",
	"collocazione":  "p.collocazione ILIKE $1",
	"autore": `EXISTS (SELECT 1 FROM prodotto_artisti pa JOIN artisti a ON a.id = pa.artista_id
	                   WHERE pa.prodotto_id = p.id AND pa.ruolo IN ('autore', 'compositore') AND a.nome ILIKE '%' || $1 || '%')`,
	"esecutore": `EXISTS (SELECT 1 FROM prodotto_artisti pa JOIN artisti a ON a.id = pa.artista_id
	                      WHERE pa.prodotto_id = p.id AND pa.ruolo NOT IN ('autore', 'compositore') AND a.nome ILIKE '%' || $1 || '%')`,
}

// CampiRicerca elenca i campi accettati da Cerca.
func CampiRicerca() []string {
	out := make([]string, 0, len(campiRicerca))
	for k := range campiRicerca {
		out = append(out, k)
	}
	return out
}

// Cerca trova i prodotti in cui il campo contiene testo, in ordine di codice.
func Cerca(ctx context.Context, campo, testo string, limit, offset int) ([]ProdottoRiga, error) {
	cond, ok := campiRicerca[campo]
	if !ok {
		return nil, fmt.Errorf("campo di ricerca sconosciuto %q", campo)
	}
	rows, err := GestionalePool.Query(ctx,
		selectRiga+" WHERE "+cond+" ORDER BY p.codice LIMIT $2 OFFSET $3",
		strings.TrimSpace(testo), limite(limit), max(offset, 0))
	if err != nil {
		return nil, fmt.Errorf("Cerca: %w", err)
	}
	return scanRighe(rows)
}

func limite(n int) int {
	if n <= 0 || n > 500 {
		return 200
	}
	return n
}

// ─── Scrittura ──────────────────────────────────────────────────────────────

// CreaProdotto crea scheda e giacenza. Se il codice è vuoto ne genera uno interno.
func CreaProdotto(ctx context.Context, in ProdottoInput) (Prodotto, error) {
	tx, err := GestionalePool.Begin(ctx)
	if err != nil {
		return Prodotto{}, err
	}
	defer tx.Rollback(ctx)

	var codice string
	if in.Codice != nil && strings.TrimSpace(*in.Codice) != "" {
		if codice, err = NormalizzaCodice(*in.Codice); err != nil {
			return Prodotto{}, err
		}
	} else if codice, err = NuovoCodiceInterno(ctx, tx); err != nil {
		return Prodotto{}, err
	}

	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO prodotti (codice) VALUES ($1) RETURNING id`, codice).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Prodotto{}, ErrCodiceEsistente
		}
		return Prodotto{}, fmt.Errorf("CreaProdotto: %w", err)
	}
	if in.Artisti == nil {
		in.Artisti = []ArtistaRuolo{}
	}
	if err := scriviProdotto(ctx, tx, id, in); err != nil {
		return Prodotto{}, err
	}
	p, err := getProdotto(ctx, tx, "p.id = $1", id)
	if err != nil {
		return Prodotto{}, err
	}
	return p, tx.Commit(ctx)
}

// AggiornaProdotto sovrascrive scheda e giacenza. Ritorna la scheda prima e dopo
// la modifica (per il registro). Il codice non si cambia da qui.
func AggiornaProdotto(ctx context.Context, id int64, in ProdottoInput) (prima, dopo Prodotto, err error) {
	tx, err := GestionalePool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)

	if _, err = tx.Exec(ctx, "SELECT 1 FROM prodotti WHERE id = $1 FOR UPDATE", id); err != nil {
		return
	}
	if prima, err = getProdotto(ctx, tx, "p.id = $1", id); err != nil {
		return
	}
	if in.Esistenza == nil {
		in.Esistenza = &prima.Esistenza
	}
	if err = scriviProdotto(ctx, tx, id, in); err != nil {
		return
	}
	if dopo, err = getProdotto(ctx, tx, "p.id = $1", id); err != nil {
		return
	}
	err = tx.Commit(ctx)
	return
}

// scriviProdotto aggiorna tutti i campi della scheda (tranne il codice) e la giacenza.
func scriviProdotto(ctx context.Context, tx pgx.Tx, id int64, in ProdottoInput) error {
	etichettaID, err := idNome(ctx, tx, "etichette", in.Marca)
	if err != nil {
		return err
	}
	formatoID, err := idNome(ctx, tx, "formati", in.Formato)
	if err != nil {
		return err
	}
	genereID, err := idNome(ctx, tx, "generi", in.Genere)
	if err != nil {
		return err
	}

	supporti := 1
	if in.QuantitaSupporti != nil && *in.QuantitaSupporti > 0 {
		supporti = *in.QuantitaSupporti
	}
	stato := "da_verificare"
	if in.StatoMB != nil && *in.StatoMB != "" {
		stato = *in.StatoMB
	}

	_, err = tx.Exec(ctx, `
		UPDATE prodotti SET
			titolo = $2, etichetta_id = $3, sigla = $4, formato_id = $5, quantita_supporti = $6,
			genere_id = $7, data_disco = $8, data_uscita = $9,
			distribuzione = $10, collocazione = $11, scorta = $12, segno_cliente = $13,
			mb_release_id = $14::uuid, discogs_release_id = $15, stato_mb = $16,
			aggiornato_il = now()
		WHERE id = $1`,
		id, pulisci(in.Titolo), etichettaID, pulisci(in.Sigla), formatoID, supporti,
		genereID, pulisci(in.DataDisco), pulisci(in.DataUscita),
		pulisci(in.Distribuzione), pulisci(in.Collocazione), in.Scorta, pulisci(in.SegnoCliente),
		pulisci(in.MBReleaseID), in.DiscogsReleaseID, stato)
	if err != nil {
		return fmt.Errorf("scheda prodotto %d: %w", id, err)
	}

	esistenza := 0
	if in.Esistenza != nil {
		esistenza = *in.Esistenza
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO giacenze (prodotto_id, esistenza, prezzo_acquisto, prezzo_vendita, iva)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (prodotto_id) DO UPDATE SET
			esistenza = EXCLUDED.esistenza, prezzo_acquisto = EXCLUDED.prezzo_acquisto,
			prezzo_vendita = EXCLUDED.prezzo_vendita, iva = EXCLUDED.iva, aggiornato_il = now()`,
		id, esistenza, in.PrezzoAcquisto, in.PrezzoVendita, in.IVA)
	if err != nil {
		return fmt.Errorf("giacenza prodotto %d: %w", id, err)
	}

	if in.Artisti != nil {
		if _, err := tx.Exec(ctx, "DELETE FROM prodotto_artisti WHERE prodotto_id = $1", id); err != nil {
			return err
		}
		for i, ar := range in.Artisti {
			nome := strings.TrimSpace(ar.Nome)
			ruolo := strings.ToLower(strings.TrimSpace(ar.Ruolo))
			if nome == "" || ruolo == "" {
				continue
			}
			artistaID, err := idArtista(ctx, tx, nome)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO prodotto_artisti (prodotto_id, artista_id, ruolo, posizione)
				VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, id, artistaID, ruolo, i+1); err != nil {
				return fmt.Errorf("artista %q: %w", nome, err)
			}
		}
	}
	return nil
}

// CancellaProdotto toglie scheda e giacenza. Rifiuta se il prodotto ha vendite.
func CancellaProdotto(ctx context.Context, id int64) (Prodotto, error) {
	p, err := GetProdotto(ctx, id)
	if err != nil {
		return p, err
	}
	_, err = GestionalePool.Exec(ctx, "DELETE FROM prodotti WHERE id = $1", id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return p, ErrProdottoConVendite
		}
		return p, fmt.Errorf("CancellaProdotto: %w", err)
	}
	return p, nil
}

// ─── Anagrafiche ────────────────────────────────────────────────────────────

var tabelleNomi = map[string]bool{"etichette": true, "formati": true, "generi": true, "artisti": true}

// idNome ritorna l'id del nome nella tabella (etichette, formati, generi),
// creandolo se non esiste. Nome vuoto → nil.
func idNome(ctx context.Context, tx pgx.Tx, tabella string, nome *string) (*int64, error) {
	n := pulisci(nome)
	if n == nil {
		return nil, nil
	}
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO `+tabella+` (nome) VALUES ($1)
		ON CONFLICT (nome) DO UPDATE SET nome = EXCLUDED.nome
		RETURNING id`, *n).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("%s %q: %w", tabella, *n, err)
	}
	return &id, nil
}

// idArtista ritorna l'artista con quel nome esatto (il primo, se ci sono omonimi),
// creandolo se non esiste.
func idArtista(ctx context.Context, tx pgx.Tx, nome string) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, "SELECT id FROM artisti WHERE nome = $1 ORDER BY id LIMIT 1", nome).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	err = tx.QueryRow(ctx, "INSERT INTO artisti (nome) VALUES ($1) RETURNING id", nome).Scan(&id)
	return id, err
}

// ElencoNomi ritorna i nomi di un'anagrafica che contengono testo (per i
// suggerimenti nei campi della scheda).
func ElencoNomi(ctx context.Context, tabella, testo string, limit int) ([]string, error) {
	if !tabelleNomi[tabella] {
		return nil, fmt.Errorf("anagrafica sconosciuta %q", tabella)
	}
	rows, err := GestionalePool.Query(ctx, `
		SELECT DISTINCT nome FROM `+tabella+`
		WHERE nome ILIKE '%' || $1 || '%'
		ORDER BY nome LIMIT $2`, strings.TrimSpace(testo), limite(limit))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// pulisci toglie gli spazi ai bordi; vuoto → nil.
func pulisci(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
