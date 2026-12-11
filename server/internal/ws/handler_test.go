package ws_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"discotec/server/internal/ws"
	"nhooyr.io/websocket"
)

func TestHandlerUnauthorized(t *testing.T) {
	hub := ws.New()
	handler := ws.Handler(hub, "secret")

	for _, url := range []string{"/ws", "/ws?token=wrong"} {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("URL %s: expected 401, got %d", url, rec.Code)
		}
	}
}

func TestHandlerRejectsAllWhenTokenEmpty(t *testing.T) {
	hub := ws.New()
	handler := ws.Handler(hub, "")

	for _, url := range []string{"/ws", "/ws?token=", "/ws?token=qualsiasi"} {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		rec := httptest.NewRecorder()
		handler(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("token vuoto, URL %s: expected 401, got %d", url, rec.Code)
		}
	}
}

func TestHandlerUpgradesOnValidToken(t *testing.T) {
	hub := ws.New()
	srv := httptest.NewServer(ws.Handler(hub, "secret"))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	wsURL := "ws://" + srv.Listener.Addr().String() + "?token=secret"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("expected successful WS upgrade, got: %v", err)
	}
	conn.Close(websocket.StatusNormalClosure, "")
}

func TestHandlerReplayBufferedEvents(t *testing.T) {
	hub := ws.New()
	hub.Broadcast("discogs_updated", map[string]string{"event": "started"})
	hub.Broadcast("discogs_updated", map[string]string{"event": "done"})

	srv := httptest.NewServer(ws.Handler(hub, "secret"))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	wsURL := "ws://" + srv.Listener.Addr().String() + "?token=secret&since=0"
	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close(websocket.StatusNormalClosure, "")

	for i := range 2 {
		_, msg, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("read event %d: %v", i, err)
		}
		var ev ws.Event
		if err := json.Unmarshal(msg, &ev); err != nil {
			t.Fatalf("unmarshal event %d: %v", i, err)
		}
		if ev.Type != "discogs_updated" {
			t.Errorf("event %d: expected type discogs_updated, got %s", i, ev.Type)
		}
		if ev.Seq != uint64(i+1) {
			t.Errorf("event %d: expected seq %d, got %d", i, i+1, ev.Seq)
		}
	}
}
