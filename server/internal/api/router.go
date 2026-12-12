package api

import (
	"net/http"

	"discotec/server/internal/audit"
	"discotec/server/internal/services"
	"discotec/server/internal/ws"
)

func NewRouter(svc *services.LookupService, hub *ws.Hub, wsToken string, auditor audit.Service, backupDir, backupFallback string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handleHealth(backupDir, backupFallback))

	// Gestionale V3: prodotti, vendite, carichi (design 2026-12-11, §3)
	mux.HandleFunc("GET /prodotti", handleElencoProdotti)
	mux.HandleFunc("GET /prodotti/cerca", handleCercaProdotti)
	mux.HandleFunc("GET /codici/{codice}", handleGetProdottoPerCodice)
	mux.HandleFunc("GET /prodotti/{id}", handleGetProdotto)
	mux.HandleFunc("POST /prodotti", handleCreaProdotto(auditor, hub))
	mux.HandleFunc("PUT /prodotti/{id}", handleAggiornaProdotto(auditor, hub))
	mux.HandleFunc("DELETE /prodotti/{id}", handleCancellaProdotto(auditor, hub))
	mux.HandleFunc("GET /prodotti/{id}/prenotazioni", handleElencoPrenotazioni)
	mux.HandleFunc("POST /prodotti/{id}/prenotazioni", handleCreaPrenotazione(auditor))
	mux.HandleFunc("DELETE /prenotazioni/{id}", handleCancellaPrenotazione(auditor))
	mux.HandleFunc("POST /vendite", handleRegistraVendita(auditor, hub))
	mux.HandleFunc("GET /vendite", handleElencoVendite)
	mux.HandleFunc("POST /carichi", handleRegistraCarico(auditor, hub))
	mux.HandleFunc("GET /anagrafiche/{tabella}", handleElencoNomi)

	// Vecchie API (schema Discogs): verranno tolte nel passo di pulizia.

	// Releases
	mux.HandleFunc("GET /releases", handleListReleases)
	mux.HandleFunc("GET /releases/{id}", handleGetRelease)
	mux.HandleFunc("POST /releases", handleUpsertRelease(auditor))
	mux.HandleFunc("DELETE /releases/{id}", handleDeleteRelease(auditor))

	// Inventario
	mux.HandleFunc("GET /inventory", handleListInventario)
	mux.HandleFunc("GET /inventory/{id}", handleGetVoceInventario)
	mux.HandleFunc("POST /inventory", handleCreateVoceInventario(auditor))
	mux.HandleFunc("PUT /inventory/{id}", handleUpdateVoceInventario(auditor))
	mux.HandleFunc("DELETE /inventory/{id}", handleDeleteVoceInventario(auditor))

	// Artisti
	mux.HandleFunc("GET /artists", handleListArtisti)
	mux.HandleFunc("GET /artists/{id}", handleGetArtista)
	mux.HandleFunc("POST /artists", handleUpsertArtista(auditor))
	mux.HandleFunc("DELETE /artists/{id}", handleDeleteArtista(auditor))

	// Etichette
	mux.HandleFunc("GET /labels", handleListEtichette)
	mux.HandleFunc("GET /labels/{id}", handleGetEtichetta)
	mux.HandleFunc("POST /labels", handleUpsertEtichetta(auditor))
	mux.HandleFunc("DELETE /labels/{id}", handleDeleteEtichetta(auditor))

	// Ricerca con fallback
	mux.HandleFunc("GET /search", handleSearch(svc))

	// WebSocket
	mux.HandleFunc("GET /ws", ws.Handler(hub, wsToken))

	// Interno
	mux.HandleFunc("POST /internal/discogs-updated", handleDiscogsUpdated(hub))
	mux.HandleFunc("POST /internal/audit/archive", handleAuditArchive(auditor))
	mux.HandleFunc("POST /internal/audit/clear", handleAuditClear(auditor))

	return audit.PostazioneMiddleware(mux)
}
