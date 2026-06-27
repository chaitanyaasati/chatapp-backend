package handlers

import (
	"net/http"

	"chatapp/internal/auth"

	"github.com/gin-gonic/gin"
)

// Router builds the gin engine with all routes and middleware.
func (h *Handler) Router() *gin.Engine {
	r := gin.Default()

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Public auth routes.
	r.POST("/auth/register", h.Register)
	r.POST("/auth/login", h.Login)

	// Authenticated routes.
	authed := r.Group("/")
	authed.Use(auth.Middleware(h.tm))
	{
		authed.GET("/groups", h.ListGroups)
		authed.POST("/groups", h.CreateGroup)
		authed.GET("/groups/:id/members", h.ListMembers)
		authed.POST("/groups/:id/members", h.AddMember)
		authed.POST("/groups/:id/freeze", h.Freeze)
		authed.POST("/groups/:id/unfreeze", h.Unfreeze)
		authed.GET("/groups/:id/messages", h.ListMessages)
		authed.POST("/groups/:id/messages", h.PostMessage)

		authed.POST("/uploads", h.UploadImage)

		authed.GET("/ws", h.WebSocket)
	}

	return r
}
