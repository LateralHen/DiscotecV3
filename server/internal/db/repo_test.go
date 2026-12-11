package db_test

import (
	"context"
	"testing"
	"time"

	"discotec/server/internal/db"
	"discotec/server/internal/testdb"
)

func setup(t *testing.T) (ctx context.Context, teardown func()) {
	t.Helper()
	// Solo DB_TEST_URL, verificata: questo test fa TRUNCATE ... CASCADE.
	testdb.URL(t)

	ctx = context.Background()
	if err := db.Open(ctx); err != nil {
		t.Fatalf("db.Open: %v", err)
	}

	// Svuota anche all'inizio: altri test (es. internal/api) possono aver
	// lasciato record nel DB di test.
	truncateAll(t, ctx)

	teardown = func() {
		truncateAll(t, ctx)
		db.Close()
	}
	return ctx, teardown
}

// truncateAll svuota le tabelle del gestionale. Viene chiamata solo dopo
// testdb.URL, quindi sempre e soltanto sul database di test.
func truncateAll(t *testing.T, ctx context.Context) {
	t.Helper()
	tables := []string{
		"Mappa_Inventario",
		"tracks", "release_identifiers", "release_formats",
		"release_labels", "release_styles", "release_genres",
		"release_artist_credits",
		"releases", "artists", "labels",
	}
	for _, tbl := range tables {
		if _, err := db.GestionalePool.Exec(ctx, "TRUNCATE "+tbl+" CASCADE"); err != nil {
			t.Logf("TRUNCATE %s: %v", tbl, err)
		}
	}
}

func sampleRelease() db.ReleaseCompleto {
	country := "UK"
	year := "1973"
	note := "Prima stampa"
	barcode := "5099902897523"
	artName := "Pink Floyd"

	return db.ReleaseCompleto{
		Release: db.Release{
			ReleaseID:   555001,
			Title:       "The Dark Side of the Moon",
			Country:     &country,
			ReleasedRaw: &year,
			Notes:       &note,
		},
		Artists: []db.ReleaseArtistCredit{
			{ArtistName: artName},
		},
		Genres: []db.ReleaseGenre{
			{Genre: "Rock"},
		},
		Styles: []db.ReleaseStyle{
			{Style: "Prog Rock"},
			{Style: "Psychedelic Rock"},
		},
		Formats: []db.ReleaseFormat{
			{Name: "Vinyl", Qty: intPtr(1)},
		},
		Labels: []db.ReleaseLabel{
			{LabelName: "Harvest", Catno: strPtr("SHVL 804")},
		},
		Identifiers: []db.ReleaseIdentifier{
			{IdentifierType: "Barcode", Value: barcode},
		},
		Tracks: []db.Track{
			{PositionRaw: strPtr("A1"), Title: "Speak to Me", DurationRaw: strPtr("1:07")},
		},
	}
}

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func TestArtist(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	a := db.Artist{ArtistID: 9999, Name: "Pink Floyd"}
	if err := db.UpsertArtist(ctx, a); err != nil {
		t.Fatalf("UpsertArtist create: %v", err)
	}

	got, err := db.GetArtist(ctx, 9999)
	if err != nil {
		t.Fatalf("GetArtist: %v", err)
	}
	if got.Name != "Pink Floyd" {
		t.Errorf("Name: got %q, want %q", got.Name, "Pink Floyd")
	}

	a.Name = "Pink Floyd (updated)"
	if err := db.UpsertArtist(ctx, a); err != nil {
		t.Fatalf("UpsertArtist update: %v", err)
	}
	got2, _ := db.GetArtist(ctx, 9999)
	if got2.Name != "Pink Floyd (updated)" {
		t.Errorf("Name after update: got %q", got2.Name)
	}

	lista, err := db.ListArtists(ctx)
	if err != nil {
		t.Fatalf("ListArtists: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListArtists len: got %d, want 1", len(lista))
	}

	if err := db.DeleteArtist(ctx, 9999); err != nil {
		t.Fatalf("DeleteArtist: %v", err)
	}
	if _, err := db.GetArtist(ctx, 9999); err == nil {
		t.Error("GetArtist dopo Delete: dovrebbe ritornare errore")
	}
	t.Log("Artist CRUD OK")
}

func TestLabel(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	l := db.Label{LabelID: 1234, Name: "Island Records"}
	if err := db.UpsertLabel(ctx, l); err != nil {
		t.Fatalf("UpsertLabel: %v", err)
	}
	got, err := db.GetLabel(ctx, 1234)
	if err != nil {
		t.Fatalf("GetLabel: %v", err)
	}
	if got.Name != "Island Records" {
		t.Errorf("Name: got %q", got.Name)
	}
	if err := db.DeleteLabel(ctx, 1234); err != nil {
		t.Fatalf("DeleteLabel: %v", err)
	}
	t.Log("Label CRUD OK")
}

func TestReleaseCompleto(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	rel := sampleRelease()

	if err := db.UpsertReleaseCompleto(ctx, rel); err != nil {
		t.Fatalf("UpsertReleaseCompleto insert: %v", err)
	}

	got, err := db.GetReleaseCompleto(ctx, 555001)
	if err != nil {
		t.Fatalf("GetReleaseCompleto: %v", err)
	}
	if got.Title != "The Dark Side of the Moon" {
		t.Errorf("Title: got %q", got.Title)
	}
	if len(got.Genres) != 1 {
		t.Errorf("Genres: got %d, want 1", len(got.Genres))
	}
	if len(got.Styles) != 2 {
		t.Errorf("Styles: got %d, want 2", len(got.Styles))
	}
	if len(got.Tracks) != 1 {
		t.Errorf("Tracks: got %d, want 1", len(got.Tracks))
	}
	if len(got.Identifiers) != 1 || got.Identifiers[0].Value != "5099902897523" {
		t.Errorf("Identifiers: got %+v", got.Identifiers)
	}

	rel.Styles = append(rel.Styles, db.ReleaseStyle{Style: "Art Rock"})
	if err := db.UpsertReleaseCompleto(ctx, rel); err != nil {
		t.Fatalf("UpsertReleaseCompleto update: %v", err)
	}
	got2, _ := db.GetReleaseCompleto(ctx, 555001)
	if len(got2.Styles) != 3 {
		t.Errorf("Styles dopo update: got %d, want 3", len(got2.Styles))
	}

	lista, err := db.ListReleases(ctx, db.ListReleaseFiltro{Title: "dark side"})
	if err != nil {
		t.Fatalf("ListReleases: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListReleases: got %d, want 1", len(lista))
	}

	if err := db.DeleteRelease(ctx, 555001); err != nil {
		t.Fatalf("DeleteRelease: %v", err)
	}
	if _, err := db.GetReleaseCompleto(ctx, 555001); err == nil {
		t.Error("GetReleaseCompleto dopo Delete: dovrebbe ritornare errore")
	}
	t.Log("ReleaseCompleto CRUD OK")
}

func TestInventario(t *testing.T) {
	ctx, down := setup(t)
	defer down()

	if err := db.UpsertReleaseCompleto(ctx, sampleRelease()); err != nil {
		t.Fatalf("prerequisito UpsertReleaseCompleto: %v", err)
	}

	rid := int64(555001)
	prezzoAcquisto := 5.00
	prezzoVendita := 12.50
	iva := 22
	dataCarico := time.Date(2024, 3, 15, 0, 0, 0, 0, time.UTC)
	cliente := "Mario Rossi"

	v := db.VoceInventario{
		ReleaseID:      &rid,
		PrezzoAcquisto: &prezzoAcquisto,
		IVA:            &iva,
		PrezzoVendita:  &prezzoVendita,
		Giacenza:       3,
		DataCarico:     &dataCarico,
		PrenotatoDa:    &cliente,
	}

	id, err := db.CreateVoceInventario(ctx, v)
	if err != nil {
		t.Fatalf("CreateVoceInventario: %v", err)
	}

	got, err := db.GetVoceInventario(ctx, id)
	if err != nil {
		t.Fatalf("GetVoceInventario: %v", err)
	}
	if got.Giacenza != 3 {
		t.Errorf("Giacenza: got %d, want 3", got.Giacenza)
	}

	got.Giacenza = 5
	if err := db.UpdateVoceInventario(ctx, got); err != nil {
		t.Fatalf("UpdateVoceInventario: %v", err)
	}

	lista, err := db.ListInventario(ctx, db.InventarioFiltro{SoloDisponibili: true})
	if err != nil {
		t.Fatalf("ListInventario: %v", err)
	}
	if len(lista) != 1 {
		t.Errorf("ListInventario: got %d, want 1", len(lista))
	}

	if err := db.DeleteVoceInventario(ctx, id); err != nil {
		t.Fatalf("DeleteVoceInventario: %v", err)
	}
	t.Log("Inventario CRUD OK")
}
