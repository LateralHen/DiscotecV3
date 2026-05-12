package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"nhooyr.io/websocket"
)

// makeConnPair creates a matched server/client websocket pair for testing.
func makeConnPair(t *testing.T) (server, client *websocket.Conn, cleanup func()) {
	t.Helper()
	serverCh := make(chan *websocket.Conn, 1)
	doneCh := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Logf("accept: %v", err)
			return
		}
		serverCh <- conn
		<-doneCh
	}))

	ctx := context.Background()
	clientConn, _, err := websocket.Dial(ctx, "ws://"+srv.Listener.Addr().String(), nil)
	if err != nil {
		srv.Close()
		t.Fatalf("makeConnPair dial: %v", err)
	}

	serverConn := <-serverCh
	return serverConn, clientConn, func() {
		close(doneCh)
		srv.Close()
	}
}

func TestBroadcastSeqIncrement(t *testing.T) {
	h := New()
	h.Broadcast("a", nil)
	h.Broadcast("b", nil)
	h.Broadcast("c", nil)

	h.mu.Lock()
	events := h.bufferedSince(0)
	h.mu.Unlock()

	if len(events) != 3 {
		t.Fatalf("expected 3 events, got %d", len(events))
	}
	for i, b := range events {
		var ev Event
		if err := json.Unmarshal(b, &ev); err != nil {
			t.Fatalf("unmarshal event %d: %v", i, err)
		}
		if ev.Seq != uint64(i+1) {
			t.Errorf("event %d: expected seq %d, got %d", i, i+1, ev.Seq)
		}
	}
}

func TestRingBufferOverflow(t *testing.T) {
	h := New()
	for i := 0; i < 101; i++ {
		h.Broadcast("test", nil)
	}

	h.mu.Lock()
	count := h.count
	events := h.bufferedSince(0)
	h.mu.Unlock()

	if count != ringSize {
		t.Errorf("expected count=%d, got %d", ringSize, count)
	}
	if len(events) != ringSize {
		t.Fatalf("expected %d events via bufferedSince, got %d", ringSize, len(events))
	}

	var first, last Event
	json.Unmarshal(events[0], &first)
	json.Unmarshal(events[ringSize-1], &last)

	if first.Seq != 2 {
		t.Errorf("oldest event: expected seq 2, got %d", first.Seq)
	}
	if last.Seq != 101 {
		t.Errorf("newest event: expected seq 101, got %d", last.Seq)
	}
}

func TestSubscribeSinceZeroReturnsAll(t *testing.T) {
	h := New()
	for i := 0; i < 5; i++ {
		h.Broadcast("test", nil)
	}

	h.mu.Lock()
	events := h.bufferedSince(0)
	h.mu.Unlock()

	if len(events) != 5 {
		t.Fatalf("expected 5 events, got %d", len(events))
	}
}

func TestSubscribeSinceFilter(t *testing.T) {
	h := New()
	h.Broadcast("a", nil) // seq 1
	h.Broadcast("b", nil) // seq 2
	h.Broadcast("c", nil) // seq 3

	h.mu.Lock()
	events := h.bufferedSince(2) // only seq > 2
	h.mu.Unlock()

	if len(events) != 1 {
		t.Fatalf("expected 1 event (since=2), got %d", len(events))
	}
	var ev Event
	json.Unmarshal(events[0], &ev)
	if ev.Seq != 3 {
		t.Errorf("expected seq 3, got %d", ev.Seq)
	}
}

func TestHubRemovesDisconnectedClient(t *testing.T) {
	h := New()

	serverConn, clientConn, cleanup := makeConnPair(t)
	defer cleanup()
	_ = clientConn

	h.subscribe(serverConn, 0)

	h.mu.Lock()
	before := len(h.conns)
	h.mu.Unlock()
	if before != 1 {
		t.Fatalf("expected 1 conn after subscribe, got %d", before)
	}

	// CloseNow forcibly closes the underlying connection;
	// subsequent Write calls on this conn will fail immediately.
	serverConn.CloseNow()

	h.Broadcast("test", nil) // write fails → conn removed

	h.mu.Lock()
	after := len(h.conns)
	h.mu.Unlock()
	if after != 0 {
		t.Errorf("expected 0 conns after CloseNow+Broadcast, got %d", after)
	}
}
