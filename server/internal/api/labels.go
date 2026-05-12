package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

func handleListEtichette(w http.ResponseWriter, r *http.Request) {
	labels, err := db.ListLabels(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, labels)
}

func handleGetEtichetta(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	l, err := db.GetLabel(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func handleUpsertEtichetta(auditor audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var l db.Label
		if err := readJSON(r, &l); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		if err := db.UpsertLabel(r.Context(), l); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		auditor.Log(r.Context(), audit.Entry{
			Action:       audit.UPDATE,
			ResourceType: "label",
			ResourceID:   strconv.FormatInt(l.LabelID, 10),
			Payload:      l,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteEtichetta(auditor audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		l, err := db.GetLabel(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := db.DeleteLabel(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		auditor.Log(r.Context(), audit.Entry{
			Action:       audit.DELETE,
			ResourceType: "label",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      l,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
