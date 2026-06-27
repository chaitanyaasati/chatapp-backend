package ws

import (
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	sendBufferSize = 64
)

// Client represents one WebSocket connection belonging to a single user. It is
// subscribed to every group the user is a member of, so it receives messages
// broadcast to any of those groups.
type Client struct {
	hub    *Hub
	conn   *websocket.Conn
	userID string
	send   chan []byte
	groups map[string]struct{}

	done      chan struct{}
	closeOnce sync.Once
}

// Register creates a client, subscribes it to the given group IDs, and starts
// its read/write pumps.
func (h *Hub) Register(conn *websocket.Conn, userID string, groupIDs []string) *Client {
	c := &Client{
		hub:    h,
		conn:   conn,
		userID: userID,
		send:   make(chan []byte, sendBufferSize),
		groups: make(map[string]struct{}, len(groupIDs)),
		done:   make(chan struct{}),
	}
	for _, gid := range groupIDs {
		c.groups[gid] = struct{}{}
		h.subscribe(gid, c)
	}

	go c.writePump()
	go c.readPump()
	return c
}

// close signals all pumps and broadcasters to stop. The send channel is never
// closed (only signaled via done), so concurrent Broadcast sends can't panic.
func (c *Client) close() {
	c.closeOnce.Do(func() {
		close(c.done)
	})
}

// readPump drains incoming frames (clients are receive-only here) and handles
// pong/keepalive. When it returns, the client is torn down.
func (c *Client) readPump() {
	defer func() {
		c.hub.removeClient(c)
		c.close()
		c.conn.Close()
	}()

	c.conn.SetReadLimit(512)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		if _, _, err := c.conn.ReadMessage(); err != nil {
			return
		}
	}
}

// writePump delivers queued messages and periodic pings to the connection.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case <-c.done:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
			return
		case msg := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
