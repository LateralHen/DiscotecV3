package db_test

// Test di integrazione per il layer repository.
// Richiedono:
//   - Container Podman discotec-db attivo
//   - File .env nella root del progetto CON variabile DB_TEST_URL, oppure
//     DB_URL (in quel caso si usa lo stesso DB principale: ATTENZIONE ai dati).
//
// La variabile DB_TEST_URL punta a discotec_v3_test.
// Ogni test fa TRUNCATE … CASCADE al suo termine per non lasciare spazzatura.
//
// Esecuzione dalla root del progetto:
//   go test ./internal/db/ -v -run TestArtista
//   go test ./internal/db/ -v

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"

	"discotec/server/internal/db"
)

// setup prepara il pool verso il DB di test e ritorna una funzione teardown
// che tronca tutte le tabelle in ordine corretto (rispettando le FK).
func setup(t *testing.T) (ctx context.Context, teardown func()) {
	t.Helper()
	_ = godotenv.Load("../../.env", ".env")

	// Usa DB_TEST_URL se disponibile, altrimenti fallback su DB_URL.
	testURL := os.Getenv("DB_TEST_URL")
	if testURL == "" {
		testURL = os.Getenv("DB_URL")
	}
	if testURL == "" {
		t.Fatal("DB_TEST_URL e DB_URL non impostate")
	}

	// Sovrascrive temporaneamente DB_URL così db.Open usa il DB di test.
	t.Setenv("DB_URL", testURL)

	ctx = context.Background()
	if err := db.Open(ctx); err != nil {
		t.Fatalf("db.Open: %v", err)
	}

	teardown = func() {
		// Tronca in ordine che non viola FK.
		tables := []string{
			"Mappa_Inventario",
			"Link_Album_Artisti",
			"Album_Tracce", "Album_Etichette", "Album_Codici",
			"Album_Supporti", "Album_Stili", "Album_Generi",
			"Album_Dettagli",
			"Anagrafica_Artisti", "Anagrafica_Etichette",
		}
		for _, tbl := range tables {
			if _, err := db.Pool.Exec(ctx, "TRUNCATE "+tbl+" CASCADE"); err != nil {
				t.Logf("teardown TRUNCATE %s: %v", tbl, err)
			}
		}
		db.Close()
	}
	return ctx, teardown
}

// ─── Anagrafiche ──────────────────────────────────────────────────────────────

func TestArtista(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	nome := "Pink Floyd"
	nomeReale := "Pink Floyd Ltd."

	// Upsert (create)
	a := db.Artista{ArtistID: 9999, Nome: &nome, NomeReale: &nomeReale}
	if err := db.UpsertArtista(ctx, a); err != nil {
		t.Fatalf("UpsertArtista create: %v", err)
	}

	// Get
	got, err := db.GetArtista(ctx, 9999)
	if err != nil {
		t.Fatalf("GetArtista: %v", err)
	}
	if *got.Nome != nome {
		t.Errorf("Nome: got %q, want %q", *got.Nome, nome)
	}

	// Upsert (update — cambia nome reale)
	updated := "Pink Floyd (band)"
	a.NomeReale = &updated
	if err := db.UpsertArtista(ctx, a); err != nil {
		t.Fatalf("UpsertArtista update: %v", err)
	}
	got2, _ := db.GetArtista(ctx, 9999)
	if *got2.NomeReale != updated {
		t.Errorf("NomeReale after update: got %q, want %q", *got2.NomeReale, updated)
	}

	// List
	lista, err := db.ListArtisti(ctx)
	if err != nil {
		t.Fatalf("ListArtisti: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListArtisti len: got %d, want 1", len(lista))
	}

	// Delete
	if err := db.DeleteArtista(ctx, 9999); err != nil {
		t.Fatalf("DeleteArtista: %v", err)
	}
	if _, err := db.GetArtista(ctx, 9999); err == nil {
		t.Error("GetArtista dopo Delete: dovrebbe ritornare errore")
	}

	t.Log("✓ Artista CRUD OK")
}

func TestEtichetta(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	nome := "Island Records"
	e := db.Etichetta{LabelID: 1234, Nome: &nome}

	if err := db.UpsertEtichetta(ctx, e); err != nil {
		t.Fatalf("UpsertEtichetta: %v", err)
	}
	got, err := db.GetEtichetta(ctx, 1234)
	if err != nil {
		t.Fatalf("GetEtichetta: %v", err)
	}
	if *got.Nome != nome {
		t.Errorf("Nome: got %q, want %q", *got.Nome, nome)
	}
	if err := db.DeleteEtichetta(ctx, 1234); err != nil {
		t.Fatalf("DeleteEtichetta: %v", err)
	}

	t.Log("✓ Etichetta CRUD OK")
}

// ─── Album ────────────────────────────────────────────────────────────────────

func sampleAlbum() db.AlbumCompleto {
	paese := "UK"
	anno := "1973"
	nota := "Prima stampa"
	artName := "Pink Floyd"
	formato := "LP"
	qta := 1
	pos := "A1"
	titTraccia := "Speak to Me"
	dur := "1:07"
	seqNo := 1

	return db.AlbumCompleto{
		AlbumDettagli: db.AlbumDettagli{
			ReleaseID:  555001,
			Titolo:     "The Dark Side of the Moon",
			Paese:      &paese,
			DataUscita: &anno,
			Note:       &nota,
		},
		Artisti: []db.LinkAlbumArtista{
			{ArtistID: 9999, ArtistName: &artName, SeqNo: 1},
		},
		Generi:  []db.AlbumGenere{{Genere: "Rock"}},
		Stili:   []db.AlbumStile{{Stile: "Prog Rock"}, {Stile: "Psychedelic Rock"}},
		Supporti: []db.AlbumSupporto{
			{Formato: &formato, Qta: &qta},
		},
		Codici: []db.AlbumCodice{
			{Tipo: "Barcode", Valore: "5099902897523"},
		},
		Etichette: []db.AlbumEtichetta{
			{LabelName: "Harvest", CatNo: "SHVL 804"},
		},
		Tracce: []db.AlbumTraccia{
			{Posizione: &pos, Titolo: &titTraccia, Durata: &dur, SeqNo: &seqNo},
		},
	}
}

func TestAlbumCompleto(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	// Artista deve esistere per la FK su Link_Album_Artisti
	nome := "Pink Floyd"
	if err := db.UpsertArtista(ctx, db.Artista{ArtistID: 9999, Nome: &nome}); err != nil {
		t.Fatalf("prerequisito UpsertArtista: %v", err)
	}

	album := sampleAlbum()

	// Upsert (insert)
	if err := db.UpsertAlbumCompleto(ctx, album); err != nil {
		t.Fatalf("UpsertAlbumCompleto insert: %v", err)
	}

	// Get
	got, err := db.GetAlbumCompleto(ctx, 555001)
	if err != nil {
		t.Fatalf("GetAlbumCompleto: %v", err)
	}
	if got.Titolo != "The Dark Side of the Moon" {
		t.Errorf("Titolo: got %q", got.Titolo)
	}
	if len(got.Generi) != 1 {
		t.Errorf("Generi: got %d, want 1", len(got.Generi))
	}
	if len(got.Stili) != 2 {
		t.Errorf("Stili: got %d, want 2", len(got.Stili))
	}
	if len(got.Tracce) != 1 {
		t.Errorf("Tracce: got %d, want 1", len(got.Tracce))
	}
	if len(got.Artisti) != 1 {
		t.Errorf("Artisti: got %d, want 1", len(got.Artisti))
	}
	t.Logf("  Album: %s | generi=%d stili=%d tracce=%d artisti=%d",
		got.Titolo, len(got.Generi), len(got.Stili), len(got.Tracce), len(got.Artisti))

	// Upsert (update — aggiunge uno stile)
	album.Stili = append(album.Stili, db.AlbumStile{Stile: "Art Rock"})
	if err := db.UpsertAlbumCompleto(ctx, album); err != nil {
		t.Fatalf("UpsertAlbumCompleto update: %v", err)
	}
	got2, _ := db.GetAlbumCompleto(ctx, 555001)
	if len(got2.Stili) != 3 {
		t.Errorf("Stili dopo update: got %d, want 3", len(got2.Stili))
	}

	// List con filtro titolo
	lista, err := db.ListAlbum(ctx, db.ListAlbumFiltro{Titolo: "dark side"})
	if err != nil {
		t.Fatalf("ListAlbum: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListAlbum: got %d risultati, want 1", len(lista))
	}

	// Delete
	if err := db.DeleteAlbum(ctx, 555001); err != nil {
		t.Fatalf("DeleteAlbum: %v", err)
	}
	if _, err := db.GetAlbumCompleto(ctx, 555001); err == nil {
		t.Error("GetAlbumCompleto dopo Delete: dovrebbe ritornare errore")
	}

	t.Log("✓ AlbumCompleto CRUD OK")
}

// ─── Inventario ───────────────────────────────────────────────────────────────

func TestInventario(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	// Prerequisiti: artista + album
	nome := "Pink Floyd"
	_ = db.UpsertArtista(ctx, db.Artista{ArtistID: 9999, Nome: &nome})

	album := sampleAlbum()
	album.Artisti = []db.LinkAlbumArtista{} // evita dipendenza da artista nella FK
	if err := db.UpsertAlbumCompleto(ctx, album); err != nil {
		t.Fatalf("prerequisito UpsertAlbumCompleto: %v", err)
	}

	rid := int64(555001)
	cliente := "Mario Rossi"
	prezzoAcquisto := 5.00
	prezzoVendita := 12.50
	iva := 22
	dataCarico := time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)

	v := db.VoceInventario{
		ReleaseID:      &rid,
		PrezzoAcquisto: &prezzoAcquisto,
		IVA:            &iva,
		PrezzoVendita:  &prezzoVendita,
		Giacenza:       3,
		DataCarico:     &dataCarico,
		PrenotatoDa:    &cliente,
	}

	// Create
	id, err := db.CreateVoceInventario(ctx, v)
	if err != nil {
		t.Fatalf("CreateVoceInventario: %v", err)
	}
	t.Logf("  Creata voce tmp_id=%d", id)

	// Get
	got, err := db.GetVoceInventario(ctx, id)
	if err != nil {
		t.Fatalf("GetVoceInventario: %v", err)
	}
	if got.Giacenza != 3 {
		t.Errorf("Giacenza: got %d, want 3", got.Giacenza)
	}
	if *got.PrezzoVendita != 12.50 {
		t.Errorf("PrezzoVendita: got %.2f, want 12.50", *got.PrezzoVendita)
	}

	// Update
	got.Giacenza = 5
	nuovoPrezzo := 14.00
	got.PrezzoVendita = &nuovoPrezzo
	if err := db.UpdateVoceInventario(ctx, got); err != nil {
		t.Fatalf("UpdateVoceInventario: %v", err)
	}
	got2, _ := db.GetVoceInventario(ctx, id)
	if got2.Giacenza != 5 {
		t.Errorf("Giacenza post-update: got %d, want 5", got2.Giacenza)
	}

	// List con filtro giacenza > 0
	lista, err := db.ListInventario(ctx, db.InventarioFiltro{SoloDisponibili: true})
	if err != nil {
		t.Fatalf("ListInventario: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListInventario: got %d, want 1", len(lista))
	}

	// List con filtro cliente
	lista2, err := db.ListInventario(ctx, db.InventarioFiltro{Cliente: "mario"})
	if err != nil {
		t.Fatalf("ListInventario cliente: %v", err)
	}
	if len(lista2) != 1 {
		t.Errorf("ListInventario cliente: got %d, want 1", len(lista2))
	}

	// Delete
	if err := db.DeleteVoceInventario(ctx, id); err != nil {
		t.Fatalf("DeleteVoceInventario: %v", err)
	}

	t.Log("✓ Inventario CRUD OK")
}
