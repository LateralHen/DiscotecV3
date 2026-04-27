package api

import (
	"net/http"
	"strconv"

	"discotec/server/internal/db"
)

func handleListInventario(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := db.InventarioFiltro{
		Cliente:         q.Get("cliente"),
		SoloDisponibili: q.Get("disponibili") == "1" || q.Get("disponibili") == "true",
	}
	if v := q.Get("release_id"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			f.ReleaseID = &id
		}
	}
	if v := q.Get("limit"); v != "" {
		f.Limit, _ = strconv.Atoi(v)
	}
	if v := q.Get("offset"); v != "" {
		f.Offset, _ = strconv.Atoi(v)
	}

	voci, err := db.ListInventario(r.Context(), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, voci)
}

func handleGetVoceInventario(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	voce, err := db.GetVoceInventario(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, voce)
}

func handleCreateVoceInventario(w http.ResponseWriter, r *http.Request) {
	var v db.VoceInventario
	if err := readJSON(r, &v); err != nil {
		writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
		return
	}
	id, err := db.CreateVoceInventario(r.Context(), v)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		TmpID int64 `json:"tmp_id"`
	}{TmpID: id})
}

func handleUpdateVoceInventario(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	var v db.VoceInventario
	if err := readJSON(r, &v); err != nil {
		writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
		return
	}
	v.TmpID = id // l'ID canonico viene dall'URL, non dal body
	if err := db.UpdateVoceInventario(r.Context(), v); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleDeleteVoceInventario(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "id non valido")
		return
	}
	if err := db.DeleteVoceInventario(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
