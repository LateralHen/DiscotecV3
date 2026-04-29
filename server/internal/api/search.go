package api

import (
	"net/http"

	"discotec/server/internal/services"
)

func handleSearch(svc *services.LookupService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		query := services.SearchQuery{
			Barcode: q.Get("barcode"),
			Title:   q.Get("q"),
		}

		if query.Barcode == "" && query.Title == "" {
			writeError(w, http.StatusBadRequest, "parametro 'barcode' o 'q' richiesto")
			return
		}

		results, err := svc.Search(r.Context(), query)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if results == nil {
			results = []services.SearchResult{}
		}
		writeJSON(w, http.StatusOK, results)
	}
}
