package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"chatapp/internal/auth"
	"chatapp/internal/models"

	"github.com/gin-gonic/gin"
)

type postMessageRequest struct {
	Type     string `json:"type" binding:"required"`
	Content  string `json:"content"`
	ImageURL string `json:"image_url"`
}

// PostMessage stores a text or image message and broadcasts it live to all
// connected group members (feature #3). Enforces membership, the >=2 members
// rule, and the freeze rule.
func (h *Handler) PostMessage(c *gin.Context) {
	groupID := c.Param("id")

	group, err := h.repo.GetGroup(c, groupID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "group not found"})
		return
	}

	userID := auth.UserID(c)
	isMember, err := h.repo.IsMember(c, groupID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "membership check failed"})
		return
	}
	if !isMember {
		c.JSON(http.StatusForbidden, gin.H{"error": "you are not a member of this group"})
		return
	}

	// Feature #4: no posting while frozen.
	if group.IsFrozen {
		c.JSON(http.StatusForbidden, gin.H{"error": "group is frozen; messaging is disabled"})
		return
	}

	// Feature #3: chatting requires at least two members.
	if group.MemberCount < 2 {
		c.JSON(http.StatusConflict, gin.H{"error": "group needs at least two members before chatting"})
		return
	}

	var req postMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	msg := &models.Message{GroupID: groupID, SenderID: userID, Type: req.Type}
	switch req.Type {
	case models.MessageTypeText:
		content := strings.TrimSpace(req.Content)
		if content == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "content is required for text messages"})
			return
		}
		msg.Content = &content
	case models.MessageTypeImage:
		if req.ImageURL == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "image_url is required for image messages"})
			return
		}
		msg.ImageURL = &req.ImageURL
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "type must be 'text' or 'image'"})
		return
	}

	saved, err := h.repo.CreateMessage(c, msg)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save message"})
		return
	}

	// Publish to the Redis backplane so every instance (including this one)
	// delivers the message to its locally-connected members of this group.
	if payload, err := json.Marshal(saved); err == nil {
		if err := h.backplane.Publish(c, groupID, payload); err != nil {
			log.Printf("backplane publish failed for group %s: %v", groupID, err)
		}
	}

	c.JSON(http.StatusCreated, saved)
}

// ListMessages returns a group's message history, newest first (feature #3).
func (h *Handler) ListMessages(c *gin.Context) {
	groupID := c.Param("id")
	if !h.requireMember(c, groupID) {
		return
	}

	limit := 50
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			limit = n
		}
	}
	var before *string
	if b := c.Query("before"); b != "" {
		before = &b
	}

	messages, err := h.repo.ListMessages(c, groupID, limit, before)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not list messages"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"messages": messages})
}
