package httpapi

import (
	"encoding/json"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/ahmed2za/ventvigil/backend/internal/domain"
)

const clientBuffer = 64

// Hub fans events out to WebSocket clients. It implements domain.EventPublisher.
// A client that falls clientBuffer events behind is dropped rather than
// allowed to slow ingest down; it reconnects and reloads the overview.
type Hub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
	gauge   prometheus.Gauge
}

func NewHub(gauge prometheus.Gauge) *Hub {
	return &Hub{clients: map[chan []byte]struct{}{}, gauge: gauge}
}

func (h *Hub) Publish(e domain.Event) {
	msg, err := json.Marshal(toEvent(e))
	if err != nil {
		return // eventJSON has no types json cannot encode
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c <- msg:
		default:
			h.remove(c)
		}
	}
}

func (h *Hub) subscribe() chan []byte {
	c := make(chan []byte, clientBuffer)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = struct{}{}
	h.gauge.Inc()
	return c
}

func (h *Hub) unsubscribe(c chan []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.remove(c)
}

// remove must be called with mu held. Closing tells the writer to hang up.
func (h *Hub) remove(c chan []byte) {
	if _, ok := h.clients[c]; ok {
		delete(h.clients, c)
		close(c)
		h.gauge.Dec()
	}
}

func (h *Hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}
