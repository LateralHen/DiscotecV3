package services

import (
	"context"
	"log"

	"discotec/server/internal/db"
)

// ReleaseSearcher è l'interfaccia comune implementata da gestionale repo,
// discogs repo, e Discogs API client.
type ReleaseSearcher interface {
	SearchByTitle(ctx context.Context, title string, limit int) ([]db.Release, error)
	SearchByBarcode(ctx context.Context, barcode string) ([]db.Release, error)
}

// SearchSource indica da quale livello proviene il risultato.
type SearchSource string

const (
	SourceGestionale SearchSource = "gestionale"
	SourceDiscogsDB  SearchSource = "discogs_db"
	SourceDiscogsAPI SearchSource = "discogs_api"
)

// SearchQuery descrive una ricerca: si imposta Title oppure Barcode.
type SearchQuery struct {
	Title   string
	Barcode string
}

// SearchResult è una singola release trovata con la sua provenienza.
type SearchResult struct {
	Release db.Release
	Source  SearchSource
}

// LookupService coordina la ricerca a 3 livelli.
type LookupService struct {
	gestionale ReleaseSearcher
	discogs    ReleaseSearcher // nil se DISCOGS_DB_URL non impostata
	api        ReleaseSearcher // nil se DISCOGS_TOKEN non impostato
}

// NewLookupService crea il service. Passa nil per disabilitare un livello.
func NewLookupService(gestionale, discogs, api ReleaseSearcher) *LookupService {
	return &LookupService{
		gestionale: gestionale,
		discogs:    discogs,
		api:        api,
	}
}

// Search esegue la ricerca a 3 livelli e ritorna i risultati del primo livello
// che produce almeno un match.
func (s *LookupService) Search(ctx context.Context, q SearchQuery) ([]SearchResult, error) {
	type level struct {
		searcher ReleaseSearcher
		source   SearchSource
	}

	levels := []level{
		{s.gestionale, SourceGestionale},
		{s.discogs, SourceDiscogsDB},
		{s.api, SourceDiscogsAPI},
	}

	for _, lvl := range levels {
		if lvl.searcher == nil {
			continue
		}

		releases, err := s.doSearch(ctx, lvl.searcher, q)
		if err != nil {
			log.Printf("[lookup] %s errore: %v — provo livello successivo", lvl.source, err)
			continue
		}
		if len(releases) > 0 {
			results := make([]SearchResult, len(releases))
			for i, r := range releases {
				results[i] = SearchResult{Release: r, Source: lvl.source}
			}
			return results, nil
		}
	}

	return nil, nil
}

func (s *LookupService) doSearch(ctx context.Context, searcher ReleaseSearcher, q SearchQuery) ([]db.Release, error) {
	if q.Barcode != "" {
		return searcher.SearchByBarcode(ctx, q.Barcode)
	}
	return searcher.SearchByTitle(ctx, q.Title, 20)
}
