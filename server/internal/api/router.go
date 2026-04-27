package api

import "net/http"

// NewRouter costruisce il mux principale del server.
// Usa i pattern method+path di net/http (Go 1.22+): "METHOD /path/{param}".
func NewRouter() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handleHealth)

	// Album
	mux.HandleFunc("GET /albums", handleListAlbum)
	mux.HandleFunc("GET /albums/{id}", handleGetAlbum)
	mux.HandleFunc("POST /albums", handleUpsertAlbum)
	mux.HandleFunc("DELETE /albums/{id}", handleDeleteAlbum)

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

	return mux
}
