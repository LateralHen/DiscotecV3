package services_test

import (
	"context"
	"errors"
	"testing"

	"discotec/server/internal/db"
	"discotec/server/internal/services"
)

type mockStore struct {
	byTitle   []db.Release
	byBarcode []db.Release
	err       error
}

func (m *mockStore) SearchByTitle(_ context.Context, _ string, _ int) ([]db.Release, error) {
	return m.byTitle, m.err
}
func (m *mockStore) SearchByBarcode(_ context.Context, _ string) ([]db.Release, error) {
	return m.byBarcode, m.err
}

func TestLookup_GestionaleFirst(t *testing.T) {
	gestionale := &mockStore{byTitle: []db.Release{{ReleaseID: 1, Title: "Dark Side"}}}
	discogs := &mockStore{}
	api := &mockStore{}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Title: "dark"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Source != services.SourceGestionale {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceGestionale)
	}
}

func TestLookup_FallsBackToDiscogs(t *testing.T) {
	gestionale := &mockStore{byTitle: []db.Release{}}
	discogs := &mockStore{byTitle: []db.Release{{ReleaseID: 2, Title: "Nevermind"}}}
	api := &mockStore{}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Title: "nevermi"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Source != services.SourceDiscogsDB {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceDiscogsDB)
	}
}

func TestLookup_FallsBackToAPI(t *testing.T) {
	gestionale := &mockStore{byTitle: []db.Release{}}
	discogs := &mockStore{err: errors.New("discogs_db non disponibile")}
	api := &mockStore{byTitle: []db.Release{{ReleaseID: 3, Title: "OK Computer"}}}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Title: "ok comp"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Source != services.SourceDiscogsAPI {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceDiscogsAPI)
	}
}

func TestLookup_ByBarcode(t *testing.T) {
	gestionale := &mockStore{byBarcode: []db.Release{}}
	discogs := &mockStore{byBarcode: []db.Release{{ReleaseID: 4, Title: "Abbey Road"}}}
	api := &mockStore{}

	svc := services.NewLookupService(gestionale, discogs, api)

	results, err := svc.Search(context.Background(), services.SearchQuery{Barcode: "077774643924"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if results[0].Source != services.SourceDiscogsDB {
		t.Errorf("source: got %q, want %q", results[0].Source, services.SourceDiscogsDB)
	}
}
