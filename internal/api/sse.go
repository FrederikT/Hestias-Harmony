package api

import (
	"encoding/json"
	"sync"
	"time"
)

const maxSSEClients = 64

// SSEHub fans out lightweight batch-level update notifications to connected PWA clients.
type SSEHub struct {
	mu      sync.RWMutex
	clients map[chan []byte]struct{}
}

func NewSSEHub() *SSEHub {
	return &SSEHub{
		clients: make(map[chan []byte]struct{}),
	}
}

// Subscribe registers a client channel if below the global concurrency cap.
func (h *SSEHub) Subscribe() (chan []byte, func(), bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.clients) >= maxSSEClients {
		return nil, nil, false
	}
	ch := make(chan []byte, 16)
	h.clients[ch] = struct{}{}

	cancel := func() {
		h.mu.Lock()
		if _, ok := h.clients[ch]; ok {
			delete(h.clients, ch)
			close(ch)
		}
		h.mu.Unlock()
	}
	return ch, cancel, true
}

// PublishBatchUpdate implements ingest.EventPublisher with a single compact event per batch.
func (h *SSEHub) PublishBatchUpdate(acceptedCount int, updatedAtUTC time.Time) {
	payload, err := json.Marshal(map[string]any{
		"accepted":     acceptedCount,
		"updatedAtUtc": updatedAtUTC.UTC(),
	})
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.clients {
		select {
		case ch <- payload:
		default:
			// Slow consumer; next poll or subsequent event will catch up.
		}
	}
}
