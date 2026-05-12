package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

func handleListArtisti(w http.ResponseWriter, r *http.Request) {
	artists, err := db.ListArtists(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, artists)
}

func handleGetArtista(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	a, err := db.GetArtist(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func handleUpsertArtista(auditor audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var a db.Artist
		if err := readJSON(r, &a); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		if err := db.UpsertArtist(r.Context(), a); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		auditor.Log(r.Context(), audit.Entry{
			Action:       audit.UPDATE,
			ResourceType: "artist",
			ResourceID:   strconv.FormatInt(a.ArtistID, 10),
			Payload:      a,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteArtista(auditor audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		a, err := db.GetArtist(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := db.DeleteArtist(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		auditor.Log(r.Context(), audit.Entry{
			Action:       audit.DELETE,
			ResourceType: "artist",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      a,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
