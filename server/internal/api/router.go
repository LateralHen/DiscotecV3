package api

import (
	"net/http"

	"discotec/server/internal/services"
	"discotec/server/internal/ws"
)

func NewRouter(svc *services.LookupService, hub *ws.Hub, wsToken string) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handleHealth)

	// Releases
	mux.HandleFunc("GET /releases", handleListReleases)
	mux.HandleFunc("GET /releases/{id}", handleGetRelease)
	mux.HandleFunc("POST /releases", handleUpsertRelease)
	mux.HandleFunc("DELETE /releases/{id}", handleDeleteRelease)

	// Inventario
	mux.HandleFunc("GET /inventory", handleListInventario)
	mux.HandleFunc("GET /inventory/{id}", handleGetVoceInventario)
	mux.HandleFunc("POST /inventory", handleCreateVoceInventario)
	mux.HandleFunc("PUT /inventory/{id}", handleUpdateVoceInventario)
	mux.HandleFunc("DELETE /inventory/{id}", handleDeleteVoceInventario)

	// Artisti
	mux.HandleFunc("GET /artists", handleListArtisti)
	mux.HandleFunc("GET /artists/{id}", handleGetArtista)
	mux.HandleFunc("POST /artists", handleUpsertArtista)
	mux.HandleFunc("DELETE /artists/{id}", handleDeleteArtista)

	// Etichette
	mux.HandleFunc("GET /labels", handleListEtichette)
	mux.HandleFunc("GET /labels/{id}", handleGetEtichetta)
	mux.HandleFunc("POST /labels", handleUpsertEtichetta)
	mux.HandleFunc("DELETE /labels/{id}", handleDeleteEtichetta)

	// Ricerca con fallback
	mux.HandleFunc("GET /search", handleSearch(svc))

	// WebSocket
	mux.HandleFunc("GET /ws", ws.Handler(hub, wsToken))

	// Interno
	mux.HandleFunc("POST /internal/discogs-updated", handleDiscogsUpdated(hub))

	return mux
}
