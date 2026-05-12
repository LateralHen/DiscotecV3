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
