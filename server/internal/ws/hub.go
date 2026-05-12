package ws

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"nhooyr.io/websocket"
)

const ringSize = 100

type Hub struct {
	mu      sync.Mutex
	conns   map[*websocket.Conn]struct{}
	ring    [ringSize][]byte
	head    int    // next write position
	count   int    // events currently in buffer (≤ ringSize)
	nextSeq uint64 // next seq to assign
}

func New() *Hub {
	return &Hub{
		conns:   make(map[*websocket.Conn]struct{}),
		nextSeq: 1,
	}
}

// Broadcast assigns a seq, encodes the event, stores it in the ring buffer,
// and sends it to all registered connections.
// Failed writes cause the connection to be removed.
func (h *Hub) Broadcast(evType string, data any) {
	var raw json.RawMessage
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			log.Printf("[ws] marshal data: %v", err)
			return
		}
		raw = b
	}

	h.mu.Lock()
	ev := Event{
		Seq:  h.nextSeq,
		Type: evType,
		TS:   time.Now().UTC(),
		Data: raw,
	}
	h.nextSeq++

	b, err := json.Marshal(ev)
	if err != nil {
		h.mu.Unlock()
		log.Printf("[ws] marshal event: %v", err)
		return
	}
	h.ring[h.head] = b
	h.head = (h.head + 1) % ringSize
	if h.count < ringSize {
		h.count++
	}

	conns := make([]*websocket.Conn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()

	// Write outside the mutex to avoid deadlock with unsubscribe.
	var failed []*websocket.Conn
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, c := range conns {
		if err := c.Write(ctx, websocket.MessageText, b); err != nil {
			failed = append(failed, c)
		}
	}

	if len(failed) > 0 {
		h.mu.Lock()
		for _, c := range failed {
			delete(h.conns, c)
		}
		h.mu.Unlock()
	}
}

// subscribe registers conn and returns buffered events with seq > since.
func (h *Hub) subscribe(conn *websocket.Conn, since uint64) [][]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.conns[conn] = struct{}{}
	return h.bufferedSince(since)
}

// unsubscribe removes conn from the hub.
func (h *Hub) unsubscribe(conn *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.conns, conn)
}

// bufferedSince returns JSON-encoded events with seq > since, oldest first.
// Must be called with h.mu held.
func (h *Hub) bufferedSince(since uint64) [][]byte {
	if h.count == 0 {
		return nil
	}
	oldest := ((h.head - h.count) % ringSize + ringSize) % ringSize
	var result [][]byte
	for i := 0; i < h.count; i++ {
		idx := (oldest + i) % ringSize
		var ev Event
		if err := json.Unmarshal(h.ring[idx], &ev); err != nil {
			continue
		}
		if ev.Seq > since {
			result = append(result, h.ring[idx])
		}
	}
	return result
}
