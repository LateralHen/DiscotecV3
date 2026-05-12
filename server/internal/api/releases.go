package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
)

func handleListReleases(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := db.ListReleaseFiltro{
		Title:   q.Get("title"),
		Country: q.Get("country"),
	}
	if v := q.Get("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v := q.Get("offset"); v != "" {
		f.Offset, _ = strconv.Atoi(v)
	}

	releases, err := db.ListReleases(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, releases)
}

func handleGetRelease(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	rc, err := db.GetReleaseCompleto(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rc)
}

func handleUpsertRelease(auditor audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var rc db.ReleaseCompleto
		if err := readJSON(r, &rc); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		if err := db.UpsertReleaseCompleto(r.Context(), rc); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		auditor.Log(r.Context(), audit.Entry{
			Action:       audit.UPDATE,
			ResourceType: "release",
			ResourceID:   strconv.FormatInt(rc.ReleaseID, 10),
			Payload:      rc,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteRelease(auditor audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "id non valido")
			return
		}
		rc, err := db.GetReleaseCompleto(r.Context(), id)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		if err := db.DeleteRelease(r.Context(), id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		auditor.Log(r.Context(), audit.Entry{
			Action:       audit.DELETE,
			ResourceType: "release",
			ResourceID:   strconv.FormatInt(id, 10),
			Payload:      rc,
		})
		w.WriteHeader(http.StatusNoContent)
	}
}
