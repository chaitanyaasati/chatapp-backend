package handlers

import (
	"net/http"

	"chatapp/internal/auth"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Allow all origins; tighten for production deployments.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// WebSocket upgrades the connection and subscribes the authenticated user to
// every group they belong to, so they receive live messages (feature #3).
// Auth is handled by the route middleware (Bearer header or ?token=).
func (h *Handler) WebSocket(c *gin.Context) {
	userID := auth.UserID(c)

	groupIDs, err := h.repo.GroupIDsForUser(c, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load groups"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		// Upgrade writes its own error response on failure.
		return
	}
	h.hub.Register(conn, userID, groupIDs)
}
