package ws

import (
	"log"
	"net/http"
	"strconv"

	"nhooyr.io/websocket"
)

// Handler returns an http.HandlerFunc that handles WebSocket upgrade.
// Con token vuoto (WS_TOKEN non impostato) rifiuta tutte le connessioni.
func Handler(hub *Hub, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" || r.URL.Query().Get("token") != token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		var since uint64
		if s := r.URL.Query().Get("since"); s != "" {
			v, err := strconv.ParseUint(s, 10, 64)
			if err != nil {
				http.Error(w, "invalid since", http.StatusBadRequest)
				return
			}
			since = v
		}

		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			InsecureSkipVerify: true,
		})
		if err != nil {
			log.Printf("[ws] accept: %v", err)
			return
		}
		defer conn.CloseNow()

		replay := hub.subscribe(conn, since)
		defer hub.unsubscribe(conn)

		ctx := r.Context()

		for _, b := range replay {
			if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
				log.Printf("[ws] replay write: %v", err)
				return
			}
		}

		// Read loop: clients send nothing, but Read detects disconnection.
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
		}
	}
}
