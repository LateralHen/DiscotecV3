package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"discotec/server/internal/audit"
	"discotec/server/internal/db"
	"discotec/server/internal/ws"
)

// erroreDB traduce gli errori del package db nel codice HTTP giusto.
func erroreDB(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, db.ErrNonTrovato):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, db.ErrCodiceNonValido):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, db.ErrCodiceEsistente),
		errors.Is(err, db.ErrEsistenzaInsufficiente),
		errors.Is(err, db.ErrProdottoConVendite):
		writeError(w, http.StatusConflict, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func idDaPath(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "id non valido")
		return 0, false
	}
	return id, true
}

func intQuery(r *http.Request, nome string) int {
	n, _ := strconv.Atoi(r.URL.Query().Get(nome))
	return n
}

// registro scrive una riga nel registro delle operazioni (audit_log), con una
// descrizione leggibile e i dati prima/dopo.
func registro(r *http.Request, a audit.Logger, azione audit.Action, tipo string, id int64, descrizione string, prima, dopo any) {
	payload := map[string]any{"descrizione": descrizione}
	if prima != nil {
		payload["prima"] = prima
	}
	if dopo != nil {
		payload["dopo"] = dopo
	}
	a.Log(r.Context(), audit.Entry{
		Action:       azione,
		ResourceType: tipo,
		ResourceID:   strconv.FormatInt(id, 10),
		Payload:      payload,
	})
}

func nomeProdotto(codice string, titolo *string) string {
	if titolo != nil && *titolo != "" {
		return codice + " – " + *titolo
	}
	return codice
}

// ─── Prodotti ───────────────────────────────────────────────────────────────

// GET /prodotti?da=<codice>&limit=200 — elenco dal codice in poi.
func handleElencoProdotti(w http.ResponseWriter, r *http.Request) {
	righe, err := db.ElencoDaCodice(r.Context(), r.URL.Query().Get("da"), intQuery(r, "limit"))
	if err != nil {
		erroreDB(w, err)
		return
	}
	writeJSON(w, http.StatusOK, righe)
}

// GET /prodotti/cerca?campo=titolo&q=otello&limit=200&offset=0
func handleCercaProdotti(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	campo, testo := q.Get("campo"), q.Get("q")
	if strings.TrimSpace(testo) == "" {
		writeError(w, http.StatusBadRequest, "parametro 'q' richiesto")
		return
	}
	righe, err := db.Cerca(r.Context(), campo, testo, intQuery(r, "limit"), intQuery(r, "offset"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%v (campi: %s)", err, strings.Join(db.CampiRicerca(), ", ")))
		return
	}
	writeJSON(w, http.StatusOK, righe)
}

// GET /prodotti/{id}
func handleGetProdotto(w http.ResponseWriter, r *http.Request) {
	id, ok := idDaPath(w, r)
	if !ok {
		return
	}
	p, err := db.GetProdotto(r.Context(), id)
	if err != nil {
		erroreDB(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// GET /codici/{codice} — scheda per codice (quello letto dal lettore)
func handleGetProdottoPerCodice(w http.ResponseWriter, r *http.Request) {
	p, err := db.GetProdottoPerCodice(r.Context(), r.PathValue("codice"))
	if err != nil {
		erroreDB(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// POST /prodotti — nuova scheda (codice vuoto = codice interno generato).
func handleCreaProdotto(a audit.Logger, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in db.ProdottoInput
		if err := readJSON(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		p, err := db.CreaProdotto(r.Context(), in)
		if err != nil {
			erroreDB(w, err)
			return
		}
		registro(r, a, audit.CREATE, "prodotto", p.ID,
			fmt.Sprintf("nuova scheda %s, esistenza %d", nomeProdotto(p.Codice, p.Titolo), p.Esistenza), nil, p)
		hub.Broadcast("prodotto_aggiornato", eventoProdotto(p))
		writeJSON(w, http.StatusCreated, p)
	}
}

// PUT /prodotti/{id} — modifica scheda e giacenza.
func handleAggiornaProdotto(a audit.Logger, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDaPath(w, r)
		if !ok {
			return
		}
		var in db.ProdottoInput
		if err := readJSON(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		prima, dopo, err := db.AggiornaProdotto(r.Context(), id, in)
		if err != nil {
			erroreDB(w, err)
			return
		}
		descr := "modificata scheda " + nomeProdotto(dopo.Codice, dopo.Titolo)
		azione := audit.UPDATE
		if prima.Esistenza != dopo.Esistenza {
			descr += fmt.Sprintf(", esistenza corretta da %d a %d", prima.Esistenza, dopo.Esistenza)
			azione = audit.RETTIFICA
		}
		registro(r, a, azione, "prodotto", id, descr, prima, dopo)
		hub.Broadcast("prodotto_aggiornato", eventoProdotto(dopo))
		writeJSON(w, http.StatusOK, dopo)
	}
}

// DELETE /prodotti/{id}
func handleCancellaProdotto(a audit.Logger, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDaPath(w, r)
		if !ok {
			return
		}
		p, err := db.CancellaProdotto(r.Context(), id)
		if err != nil {
			erroreDB(w, err)
			return
		}
		registro(r, a, audit.DELETE, "prodotto", id, "cancellata scheda "+nomeProdotto(p.Codice, p.Titolo), p, nil)
		hub.Broadcast("prodotto_cancellato", map[string]any{"id": id, "codice": p.Codice})
		w.WriteHeader(http.StatusNoContent)
	}
}

func eventoProdotto(p db.Prodotto) map[string]any {
	return map[string]any{"id": p.ID, "codice": p.Codice, "esistenza": p.Esistenza}
}

// ─── Vendite e carichi ──────────────────────────────────────────────────────

// POST /vendite — una Conferma del pannello Vendita.
func handleRegistraVendita(a audit.Logger, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in db.VenditaInput
		if err := readJSON(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		v, esito, err := db.RegistraVendita(r.Context(), in)
		if err != nil {
			erroreDB(w, err)
			return
		}
		riga := v.Righe[0]
		verbo := "venduti"
		q := riga.Quantita
		if q < 0 {
			verbo, q = "resi", -q
		}
		prezzo := "senza prezzo"
		if riga.PrezzoUnitario != nil {
			prezzo = fmt.Sprintf("a %.2f €", *riga.PrezzoUnitario)
		}
		registro(r, a, audit.VENDITA, "vendita", v.ID,
			fmt.Sprintf("%s %d pezzi di %s %s, esistenza da %d a %d",
				verbo, q, nomeProdotto(esito.Codice, esito.Titolo), prezzo, esito.Prima, esito.Esistenza),
			nil, v)
		hub.Broadcast("prodotto_aggiornato", map[string]any{"id": esito.ProdottoID, "codice": esito.Codice, "esistenza": esito.Esistenza})
		writeJSON(w, http.StatusCreated, map[string]any{"vendita": v, "esito": esito})
	}
}

// GET /vendite?dal=2026-12-01&al=2026-12-31 (date incluse; senza parametri: oggi)
func handleElencoVendite(w http.ResponseWriter, r *http.Request) {
	oggi := time.Now()
	dal := time.Date(oggi.Year(), oggi.Month(), oggi.Day(), 0, 0, 0, 0, time.Local)
	al := dal
	var err error
	if s := r.URL.Query().Get("dal"); s != "" {
		if dal, err = time.ParseInLocation("2006-01-02", s, time.Local); err != nil {
			writeError(w, http.StatusBadRequest, "data 'dal' non valida (AAAA-MM-GG)")
			return
		}
		al = dal
	}
	if s := r.URL.Query().Get("al"); s != "" {
		if al, err = time.ParseInLocation("2006-01-02", s, time.Local); err != nil {
			writeError(w, http.StatusBadRequest, "data 'al' non valida (AAAA-MM-GG)")
			return
		}
	}
	vendite, err := db.ElencoVendite(r.Context(), dal, al.AddDate(0, 0, 1))
	if err != nil {
		erroreDB(w, err)
		return
	}
	writeJSON(w, http.StatusOK, vendite)
}

// POST /carichi — un carico dalla schermata Carico. 404 se il codice non esiste.
func handleRegistraCarico(a audit.Logger, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in db.CaricoInput
		if err := readJSON(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		esito, err := db.RegistraCarico(r.Context(), in)
		if err != nil {
			if errors.Is(err, db.ErrNonTrovato) || errors.Is(err, db.ErrCodiceNonValido) {
				erroreDB(w, err)
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		descr := fmt.Sprintf("caricati %d pezzi di %s, esistenza da %d a %d",
			in.Quantita, nomeProdotto(esito.Codice, esito.Titolo), esito.Prima, esito.Esistenza)
		if in.Note != nil && strings.TrimSpace(*in.Note) != "" {
			descr += " (" + strings.TrimSpace(*in.Note) + ")"
		}
		registro(r, a, audit.CARICO, "prodotto", esito.ProdottoID, descr, nil, esito)
		hub.Broadcast("prodotto_aggiornato", map[string]any{"id": esito.ProdottoID, "codice": esito.Codice, "esistenza": esito.Esistenza})
		writeJSON(w, http.StatusOK, esito)
	}
}

// ─── Prenotazioni ───────────────────────────────────────────────────────────

// GET /prodotti/{id}/prenotazioni
func handleElencoPrenotazioni(w http.ResponseWriter, r *http.Request) {
	id, ok := idDaPath(w, r)
	if !ok {
		return
	}
	out, err := db.ElencoPrenotazioni(r.Context(), id)
	if err != nil {
		erroreDB(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// POST /prodotti/{id}/prenotazioni  {"cliente": "...", "note": "..."}
func handleCreaPrenotazione(a audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDaPath(w, r)
		if !ok {
			return
		}
		var p db.Prenotazione
		if err := readJSON(r, &p); err != nil {
			writeError(w, http.StatusBadRequest, "body non valido: "+err.Error())
			return
		}
		p.ProdottoID = id
		p, err := db.CreaPrenotazione(r.Context(), p)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		registro(r, a, audit.CREATE, "prenotazione", p.ID,
			fmt.Sprintf("prenotazione di %s per il prodotto %d", p.Cliente, id), nil, p)
		writeJSON(w, http.StatusCreated, p)
	}
}

// DELETE /prenotazioni/{id}
func handleCancellaPrenotazione(a audit.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := idDaPath(w, r)
		if !ok {
			return
		}
		if err := db.CancellaPrenotazione(r.Context(), id); err != nil {
			erroreDB(w, err)
			return
		}
		registro(r, a, audit.DELETE, "prenotazione", id, fmt.Sprintf("cancellata prenotazione %d", id), nil, nil)
		w.WriteHeader(http.StatusNoContent)
	}
}

// ─── Anagrafiche ────────────────────────────────────────────────────────────

// GET /anagrafiche/{tabella}?q=dec — suggerimenti per i campi della scheda
// (tabella: etichette, formati, generi, artisti).
func handleElencoNomi(w http.ResponseWriter, r *http.Request) {
	nomi, err := db.ElencoNomi(r.Context(), r.PathValue("tabella"), r.URL.Query().Get("q"), intQuery(r, "limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, nomi)
}
