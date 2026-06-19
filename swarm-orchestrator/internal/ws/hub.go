package ws

import (
	"encoding/json"
	"sync"

	"github.com/gorilla/websocket"
)

// Hub manages all active WebSocket connections and broadcasts messages.
// Each connection gets a dedicated writer goroutine so concurrent Broadcast
// calls never race on a single websocket.Conn (gorilla/websocket is not
// concurrent-write-safe).
type Hub struct {
	mu      sync.RWMutex
	clients map[*websocket.Conn]chan []byte
}

func NewHub() *Hub {
	return &Hub{clients: make(map[*websocket.Conn]chan []byte)}
}

// Register adds a connection and starts its writer goroutine.
func (h *Hub) Register(conn *websocket.Conn) {
	ch := make(chan []byte, 64)
	h.mu.Lock()
	h.clients[conn] = ch
	h.mu.Unlock()

	go func() {
		for msg := range ch {
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}()
}

// Unregister removes a connection, drains its channel and closes the socket.
func (h *Hub) Unregister(conn *websocket.Conn) {
	h.mu.Lock()
	ch, ok := h.clients[conn]
	if ok {
		delete(h.clients, conn)
	}
	h.mu.Unlock()
	if ok {
		close(ch)
	}
	conn.Close()
}

// Broadcast sends a JSON-encoded payload to all connected clients.
// Non-blocking: slow clients are skipped rather than blocking the caller.
func (h *Hub) Broadcast(payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, ch := range h.clients {
		select {
		case ch <- data:
		default: // drop for lagging clients
		}
	}
}
