package realtime

import (
	"sync"
	"time"
)

type Event struct {
	ID          int64
	WorkspaceID string
	IssueID     string
	Type        string
	Payload     map[string]any
	CreatedAt   time.Time
}

type Hub struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan Event]struct{}
}

func NewHub() *Hub {
	return &Hub{subscribers: map[string]map[chan Event]struct{}{}}
}

func (h *Hub) Subscribe(issueID string) (<-chan Event, func()) {
	channel := make(chan Event, 64)
	h.mu.Lock()
	if h.subscribers[issueID] == nil {
		h.subscribers[issueID] = map[chan Event]struct{}{}
	}
	h.subscribers[issueID][channel] = struct{}{}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		if subscribers, ok := h.subscribers[issueID]; ok {
			if _, exists := subscribers[channel]; exists {
				delete(subscribers, channel)
				close(channel)
			}
			if len(subscribers) == 0 {
				delete(h.subscribers, issueID)
			}
		}
		h.mu.Unlock()
	}
	return channel, unsubscribe
}

// Publish never blocks. Live delivery is best effort; the outbox remains the
// replay authority for reconnecting clients.
func (h *Hub) Publish(event Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for channel := range h.subscribers[event.IssueID] {
		select {
		case channel <- event:
		default:
		}
	}
}

func (h *Hub) SubscriberCount(issueID string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subscribers[issueID])
}
