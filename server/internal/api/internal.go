package api

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"

	"discotec/server/internal/ws"
)

type discogsEvent struct {
	Event    string `json:"event"`
	DumpDate string `json:"dump_date"`
	Message  string `json:"message"`
}

func handleDiscogsUpdated(hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || (host != "127.0.0.1" && host != "::1") {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, 4096))
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		var ev discogsEvent
		if err := json.Unmarshal(body, &ev); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		log.Printf("[discogs] event=%s dump=%s msg=%s", ev.Event, ev.DumpDate, ev.Message)
		hub.Broadcast("discogs_updated", ev)
		w.WriteHeader(http.StatusOK)
	}
}
