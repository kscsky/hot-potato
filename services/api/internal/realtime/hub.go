package realtime

import (
	"sync"
	"time"
)

type Event struct {
	ID          int64
	WorkspaceID string
	IssueID     string
	UserID      string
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

func (h *Hub) Subscribe(topic string) (<-chan Event, func()) {
	channel := make(chan Event, 64)
	h.mu.Lock()
	if h.subscribers[topic] == nil {
		h.subscribers[topic] = map[chan Event]struct{}{}
	}
	h.subscribers[topic][channel] = struct{}{}
	h.mu.Unlock()

	unsubscribe := func() {
		h.mu.Lock()
		if subscribers, ok := h.subscribers[topic]; ok {
			if _, exists := subscribers[channel]; exists {
				delete(subscribers, channel)
				close(channel)
			}
			if len(subscribers) == 0 {
				delete(h.subscribers, topic)
			}
		}
		h.mu.Unlock()
	}
	return channel, unsubscribe
}

// Publish never blocks. Live delivery is best effort; the outbox remains the
// replay authority for reconnecting clients.
func (h *Hub) Publish(event Event) {
	if event.IssueID != "" {
		h.publish("issue:"+event.IssueID, event)
	}
	if event.UserID != "" {
		h.publish("user:"+event.UserID, event)
	}
}

func (h *Hub) publish(topic string, event Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for channel := range h.subscribers[topic] {
		select {
		case channel <- event:
		default:
		}
	}
}

func (h *Hub) SubscriberCount(topic string) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subscribers[topic])
}
