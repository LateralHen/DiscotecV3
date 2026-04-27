package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/db"
)

func handleListEtichette(w http.ResponseWriter, r *http.Request) {
	etichette, err := db.ListEtichette(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, etichette)
}

func handleGetEtichetta(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	etichetta, err := db.GetEtichetta(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, etichetta)
}

func handleUpsertEtichetta(w http.ResponseWriter, r *http.Request) {
	var e db.Etichetta
	if err := readJSON(r, &e); err != nil {
		writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
		return
	}
	if err := db.UpsertEtichetta(r.Context(), e); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleDeleteEtichetta(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	if err := db.DeleteEtichetta(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
