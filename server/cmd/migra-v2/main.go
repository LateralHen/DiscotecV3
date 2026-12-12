//go:build migrav2

// Escluso dalla build normale finché non lavoriamo al servizio di importazione:
// richiede modernc.org/sqlite, che non è ancora in go.mod.
// Per usarlo: go get modernc.org/sqlite@latest  e poi  go run -tags migrav2 ./cmd/migra-v2

// migra-v2 importa il database della V2 (SQLite) nelle tabelle del gestionale V3.
//
// Uso, dalla cartella server:
//
//	go run ./cmd/migra-v2                     (legge C:\Discotec\Discotec.db)
//	go run ./cmd/migra-v2 -v2 D:\copia\Discotec.db
//	go run ./cmd/migra-v2 -ricomincia         (svuota prima le tabelle V3)
//
// Cosa fa (design §5, docs/superpowers/specs/2026-12-11-articoli-musicbrainz-discogs-design.md):
//   - crea le tabelle V3 se mancano (schema_gestionale.sql);
//   - Articoli → etichette, artisti, generi, formati, prodotti, prodotto_artisti, giacenze;
//   - Fornitori → fornitori, così com'è;
//   - Venduti NON si migra: viene esportata in un CSV a parte.
//
// Il database della V2 viene solo letto. Tutto l'import avviene in una sola
// transazione: se qualcosa va storto non resta niente a metà.
package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"discotec/server/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

// Prezzi sopra questa soglia sono considerati lire: si importano vuoti.
const sogliaLire = 1000.0

type articoloV2 struct {
	Codice                          string
	Marca, Sigla, Autore, Esecutore any
	Titolo, Tipo                    any
	Quantita                        int64
	Distribuzione, Collocazione     any
	DataFC, DataUscita, Genere      any
	Esistenza                       int64
	Scorta                          any
	Cliente                         any
	PrezzoVendita, PrezzoListino    any
	Iva                             any
}

type contatori struct {
	articoli, lireVendita, lireAcquisto, codiciCorti int
	etichette, artisti, generi, formati              int
	fornitori, venduti, vendutiOrfani                int
}

func main() {
	v2Path := flag.String("v2", `C:\Discotec\Discotec.db`, "percorso del database SQLite della V2")
	csvPath := flag.String("venduti-csv", "v2-venduti.csv", "file CSV in cui esportare la tabella Venduti")
	ricomincia := flag.Bool("ricomincia", false, "svuota le tabelle V3 prima dell'import (cancella anche le vendite!)")
	flag.Parse()

	_ = godotenv.Load()
	dsn := os.Getenv("DB_URL")
	if dsn == "" {
		log.Fatal("DB_URL non impostata: lancia il comando dalla cartella server (dove c'è .env)")
	}

	ctx := context.Background()
	start := time.Now()

	// ── V2 in sola lettura ──
	if _, err := os.Stat(*v2Path); err != nil {
		log.Fatalf("database V2 non trovato: %v", err)
	}
	v2, err := sql.Open("sqlite", *v2Path)
	if err != nil {
		log.Fatalf("apertura V2: %v", err)
	}
	defer v2.Close()
	if _, err := v2.Exec("PRAGMA query_only = ON"); err != nil {
		log.Fatalf("V2 in sola lettura: %v", err)
	}

	// ── Gestionale ──
	pg, err := pgx.Connect(ctx, dsn)
	if err != nil {
		log.Fatalf("connessione al gestionale: %v", err)
	}
	defer pg.Close(ctx)

	if _, err := pg.Exec(ctx, db.SchemaGestionale); err != nil {
		log.Fatalf("creazione tabelle V3: %v", err)
	}

	var esistenti int
	if err := pg.QueryRow(ctx, "SELECT count(*) FROM prodotti").Scan(&esistenti); err != nil {
		log.Fatalf("controllo prodotti: %v", err)
	}
	if esistenti > 0 && !*ricomincia {
		log.Fatalf("la tabella prodotti contiene già %d righe. Usa -ricomincia per svuotare e rifare l'import.", esistenti)
	}

	// ── Lettura V2 ──
	articoli, codiciV2, err := leggiArticoli(ctx, v2)
	if err != nil {
		log.Fatalf("lettura Articoli: %v", err)
	}
	fornitori, err := leggiFornitori(ctx, v2)
	if err != nil {
		log.Fatalf("lettura Fornitori: %v", err)
	}
	log.Printf("letti %d articoli e %d fornitori dalla V2", len(articoli), len(fornitori))

	// ── Import in una transazione ──
	var c contatori
	tx, err := pg.Begin(ctx)
	if err != nil {
		log.Fatalf("begin: %v", err)
	}
	defer tx.Rollback(ctx) // non fa niente dopo il commit

	if *ricomincia {
		log.Println("-ricomincia: svuoto le tabelle V3")
		if _, err := tx.Exec(ctx, `TRUNCATE prodotto_artisti, giacenze, prenotazioni, vendita_righe, vendite,
			prodotti, etichette, artisti, generi, formati, fornitori RESTART IDENTITY CASCADE`); err != nil {
			log.Fatalf("truncate: %v", err)
		}
	}

	if err := importa(ctx, tx, articoli, fornitori, &c); err != nil {
		log.Fatalf("import: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		log.Fatalf("commit: %v", err)
	}

	// ── Venduti → CSV ──
	if err := esportaVenduti(ctx, v2, *csvPath, codiciV2, &c); err != nil {
		log.Fatalf("export Venduti: %v", err)
	}

	fmt.Println()
	fmt.Println("Migrazione completata in", time.Since(start).Round(time.Second))
	fmt.Printf("  prodotti:            %d\n", c.articoli)
	fmt.Printf("  etichette:           %d\n", c.etichette)
	fmt.Printf("  artisti:             %d\n", c.artisti)
	fmt.Printf("  generi:              %d\n", c.generi)
	fmt.Printf("  formati:             %d\n", c.formati)
	fmt.Printf("  fornitori (legacy):  %d\n", c.fornitori)
	fmt.Printf("  prezzi di vendita in lire, importati vuoti:  %d\n", c.lireVendita)
	fmt.Printf("  prezzi di acquisto in lire, importati vuoti: %d\n", c.lireAcquisto)
	fmt.Printf("  codici con meno di 8 cifre (non barcode):    %d\n", c.codiciCorti)
	fmt.Printf("  Venduti esportati in %s: %d righe (%d con codice inesistente)\n", *csvPath, c.venduti, c.vendutiOrfani)
}

// ─── Lettura ────────────────────────────────────────────────────────────────

func leggiArticoli(ctx context.Context, v2 *sql.DB) ([]articoloV2, map[string]bool, error) {
	rows, err := v2.QueryContext(ctx, `
		SELECT Codice, Marca, Sigla, Autore, Esecutore, Titolo, Tipo, "Quantità",
		       Distribuzione, Collocazione, DataFC, DataUscita, Genere,
		       Esistenza, Scorta, Cliente, PrezzoVendita, PrezzoListino, Iva
		FROM Articoli`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var out []articoloV2
	codici := map[string]bool{}
	for rows.Next() {
		var (
			codice                                  any
			marca, sigla, autore, esecutore, titolo sql.NullString
			tipo, distribuzione, collocazione       sql.NullString
			dataFC, dataUscita, genere, cliente     sql.NullString
			prezzoVendita, prezzoListino, iva       sql.NullString
			quantita, esistenza, scorta             sql.NullInt64
		)
		if err := rows.Scan(&codice, &marca, &sigla, &autore, &esecutore, &titolo, &tipo, &quantita,
			&distribuzione, &collocazione, &dataFC, &dataUscita, &genere,
			&esistenza, &scorta, &cliente, &prezzoVendita, &prezzoListino, &iva); err != nil {
			return nil, nil, err
		}

		cod, err := normalizzaCodice(codice)
		if err != nil {
			return nil, nil, err
		}
		codici[cod] = true

		a := articoloV2{
			Codice:        cod,
			Marca:         testo(marca),
			Sigla:         testo(sigla),
			Autore:        testo(autore),
			Esecutore:     testo(esecutore),
			Titolo:        testo(titolo),
			Tipo:          testo(tipo),
			Quantita:      1,
			Distribuzione: testo(distribuzione),
			Collocazione:  testo(collocazione),
			DataFC:        testo(dataFC),
			DataUscita:    testo(dataUscita),
			Genere:        testo(genere),
			Cliente:       testo(cliente),
			PrezzoVendita: testo(prezzoVendita),
			PrezzoListino: testo(prezzoListino),
			Iva:           testo(iva),
		}
		if quantita.Valid && quantita.Int64 > 0 {
			a.Quantita = quantita.Int64
		}
		if esistenza.Valid {
			a.Esistenza = esistenza.Int64
		}
		if scorta.Valid && scorta.Int64 > 0 {
			a.Scorta = scorta.Int64
		}
		out = append(out, a)
	}
	return out, codici, rows.Err()
}

func leggiFornitori(ctx context.Context, v2 *sql.DB) ([][]any, error) {
	rows, err := v2.QueryContext(ctx, `
		SELECT Fornitore, RagioneSociale, Indirizzo, Comune, Cap, Provincia,
		       PartitaIva, Prefisso, Telefono, PrefissoFax, Fax
		FROM Fornitori`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out [][]any
	for rows.Next() {
		vals := make([]sql.NullString, 11)
		ptrs := make([]any, 11)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		riga := make([]any, 11)
		for i, v := range vals {
			riga[i] = testo(v)
		}
		out = append(out, riga)
	}
	return out, rows.Err()
}

// ─── Import ─────────────────────────────────────────────────────────────────

func importa(ctx context.Context, tx pgx.Tx, articoli []articoloV2, fornitori [][]any, c *contatori) error {
	// Anagrafiche: un nome distinto = una riga.
	etichette, err := importaNomi(ctx, tx, "etichette", articoli, func(a articoloV2) []any { return []any{a.Marca} })
	if err != nil {
		return err
	}
	artisti, err := importaNomi(ctx, tx, "artisti", articoli, func(a articoloV2) []any { return []any{a.Autore, a.Esecutore} })
	if err != nil {
		return err
	}
	generi, err := importaNomi(ctx, tx, "generi", articoli, func(a articoloV2) []any { return []any{a.Genere} })
	if err != nil {
		return err
	}
	formati, err := importaNomi(ctx, tx, "formati", articoli, func(a articoloV2) []any { return []any{a.Tipo} })
	if err != nil {
		return err
	}
	c.etichette, c.artisti, c.generi, c.formati = len(etichette), len(artisti), len(generi), len(formati)
	log.Printf("anagrafiche: %d etichette, %d artisti, %d generi, %d formati", c.etichette, c.artisti, c.generi, c.formati)

	// Prodotti.
	righe := make([][]any, 0, len(articoli))
	for _, a := range articoli {
		if len(strings.TrimLeft(a.Codice, "0")) < 8 {
			c.codiciCorti++
		}
		righe = append(righe, []any{
			a.Codice, a.Titolo, idDi(etichette, a.Marca), a.Sigla, idDi(formati, a.Tipo), a.Quantita,
			idDi(generi, a.Genere), a.DataFC, a.DataUscita,
			a.Distribuzione, a.Collocazione, a.Scorta, a.Cliente,
		})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"prodotti"}, []string{
		"codice", "titolo", "etichetta_id", "sigla", "formato_id", "quantita_supporti",
		"genere_id", "data_disco", "data_uscita",
		"distribuzione", "collocazione", "scorta", "segno_cliente",
	}, pgx.CopyFromRows(righe)); err != nil {
		return fmt.Errorf("prodotti: %w", err)
	}
	c.articoli = len(righe)
	log.Printf("prodotti: %d", c.articoli)

	idProdotto, err := mappaID(ctx, tx, "SELECT codice, id FROM prodotti")
	if err != nil {
		return err
	}

	// Artisti dei prodotti, con il ruolo del campo di origine.
	var pa [][]any
	for _, a := range articoli {
		pid := idProdotto[a.Codice]
		if id := idDi(artisti, a.Autore); id != nil {
			pa = append(pa, []any{pid, id, "autore", int32(1)})
		}
		if id := idDi(artisti, a.Esecutore); id != nil {
			pa = append(pa, []any{pid, id, "esecutore", int32(1)})
		}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"prodotto_artisti"},
		[]string{"prodotto_id", "artista_id", "ruolo", "posizione"}, pgx.CopyFromRows(pa)); err != nil {
		return fmt.Errorf("prodotto_artisti: %w", err)
	}
	log.Printf("prodotto_artisti: %d", len(pa))

	// Giacenze.
	gi := make([][]any, 0, len(articoli))
	for _, a := range articoli {
		pv, lireV := prezzo(a.PrezzoVendita)
		pacq, lireA := prezzo(a.PrezzoListino)
		if lireV {
			c.lireVendita++
		}
		if lireA {
			c.lireAcquisto++
		}
		gi = append(gi, []any{idProdotto[a.Codice], int32(a.Esistenza), pacq, pv, intero(a.Iva)})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"giacenze"},
		[]string{"prodotto_id", "esistenza", "prezzo_acquisto", "prezzo_vendita", "iva"}, pgx.CopyFromRows(gi)); err != nil {
		return fmt.Errorf("giacenze: %w", err)
	}
	log.Printf("giacenze: %d", len(gi))

	// Fornitori, così come sono.
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"fornitori"}, []string{
		"fornitore", "ragione_sociale", "indirizzo", "comune", "cap", "provincia",
		"partita_iva", "prefisso", "telefono", "prefisso_fax", "fax",
	}, pgx.CopyFromRows(fornitori)); err != nil {
		return fmt.Errorf("fornitori: %w", err)
	}
	c.fornitori = len(fornitori)
	return nil
}

// importaNomi inserisce i nomi distinti restituiti da estrai nella tabella
// (colonna nome) e ritorna la mappa nome → id.
func importaNomi(ctx context.Context, tx pgx.Tx, tabella string, articoli []articoloV2, estrai func(articoloV2) []any) (map[string]int64, error) {
	visti := map[string]bool{}
	var righe [][]any
	for _, a := range articoli {
		for _, v := range estrai(a) {
			s, ok := v.(string)
			if !ok || visti[s] {
				continue
			}
			visti[s] = true
			righe = append(righe, []any{s})
		}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{tabella}, []string{"nome"}, pgx.CopyFromRows(righe)); err != nil {
		return nil, fmt.Errorf("%s: %w", tabella, err)
	}
	return mappaID(ctx, tx, "SELECT nome, id FROM "+tabella)
}

func mappaID(ctx context.Context, tx pgx.Tx, query string) (map[string]int64, error) {
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]int64{}
	for rows.Next() {
		var k string
		var id int64
		if err := rows.Scan(&k, &id); err != nil {
			return nil, err
		}
		m[k] = id
	}
	return m, rows.Err()
}

// ─── Venduti → CSV ──────────────────────────────────────────────────────────

func esportaVenduti(ctx context.Context, v2 *sql.DB, path string, codiciV2 map[string]bool, c *contatori) error {
	rows, err := v2.QueryContext(ctx, `SELECT Codice, Quantita FROM Venduti`)
	if err != nil {
		return err
	}
	defer rows.Close()

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	f.WriteString("\uFEFF") // BOM: Excel apre correttamente le lettere accentate

	w := csv.NewWriter(f)
	w.Comma = ';'
	w.Write([]string{"Codice", "Quantita", "ArticoloEsistente"})
	for rows.Next() {
		var cod, qta sql.NullString
		if err := rows.Scan(&cod, &qta); err != nil {
			return err
		}
		esiste := "no"
		if n, err := normalizzaCodice(strings.TrimSpace(cod.String)); err == nil && codiciV2[n] {
			esiste = "si"
		} else {
			c.vendutiOrfani++
		}
		w.Write([]string{cod.String, qta.String, esiste})
		c.venduti++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	w.Flush()
	return w.Error()
}

// ─── Normalizzazione ────────────────────────────────────────────────────────

// normalizzaCodice porta il codice a testo di almeno 13 cifre con gli zeri
// iniziali (persi nella V2 perché il codice era un numero). La stessa regola
// va applicata dal server quando si cerca un codice letto dal lettore.
func normalizzaCodice(v any) (string, error) {
	var s string
	switch x := v.(type) {
	case int64:
		s = strconv.FormatInt(x, 10)
	case float64:
		s = strconv.FormatInt(int64(x), 10)
	case string:
		s = strings.TrimSpace(x)
	case []byte:
		s = strings.TrimSpace(string(x))
	default:
		return "", fmt.Errorf("codice di tipo inatteso %T", v)
	}
	if s == "" {
		return "", errors.New("codice vuoto")
	}
	if _, err := strconv.ParseUint(s, 10, 64); err != nil {
		return "", fmt.Errorf("codice non numerico %q", s)
	}
	if len(s) < 13 {
		s = strings.Repeat("0", 13-len(s)) + s
	}
	return s, nil
}

// testo pulisce un campo di testo: spazi ai bordi via, vuoto → NULL.
func testo(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	s := strings.TrimSpace(strings.ReplaceAll(v.String, "\x00", ""))
	if s == "" {
		return nil
	}
	return s
}

func idDi(m map[string]int64, v any) any {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	return m[s]
}

// prezzo converte il testo della V2 in numero. Ritorna nil (e lire=true) per i
// prezzi ancora in lire, nil per quelli illeggibili.
func prezzo(v any) (val any, lire bool) {
	s, ok := v.(string)
	if !ok {
		return nil, false
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
	if err != nil {
		return nil, false
	}
	if f > sogliaLire {
		return nil, true
	}
	return math.Round(f*100) / 100, false
}

func intero(v any) any {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return int32(n)
}
