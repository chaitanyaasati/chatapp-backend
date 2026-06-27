package ws

import (
	"sync"
)

// Hub maintains the set of connected clients per group and fans out broadcast
// messages to them. A single mutex guards the maps; broadcasts are delivered
// to each client's buffered send channel without blocking the caller.
type Hub struct {
	mu sync.RWMutex
	// groupID -> set of clients subscribed to that group
	groups map[string]map[*Client]struct{}
}

func NewHub() *Hub {
	return &Hub{groups: make(map[string]map[*Client]struct{})}
}

// subscribe registers a client for a group.
func (h *Hub) subscribe(groupID string, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set, ok := h.groups[groupID]
	if !ok {
		set = make(map[*Client]struct{})
		h.groups[groupID] = set
	}
	set[c] = struct{}{}
}

// removeClient unsubscribes a client from all of its groups.
func (h *Hub) removeClient(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for groupID := range c.groups {
		if set, ok := h.groups[groupID]; ok {
			delete(set, c)
			if len(set) == 0 {
				delete(h.groups, groupID)
			}
		}
	}
}

// Broadcast sends payload to every client currently subscribed to groupID.
// Clients whose send buffer is full are dropped to avoid blocking the hub.
func (h *Hub) Broadcast(groupID string, payload []byte) {
	h.mu.RLock()
	set := h.groups[groupID]
	clients := make([]*Client, 0, len(set))
	for c := range set {
		clients = append(clients, c)
	}
	h.mu.RUnlock()

	for _, c := range clients {
		select {
		case c.send <- payload:
		case <-c.done:
			// Client already closing; skip it.
		default:
			// Slow consumer: drop the connection.
			c.close()
		}
	}
}
