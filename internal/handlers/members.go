package handlers

import (
	"errors"
	"net/http"
	"strings"

	"chatapp/internal/repository"

	"github.com/gin-gonic/gin"
)

type addMemberRequest struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
}

// AddMember adds a user (by ID or email) to a group (feature #2). Any existing
// member may add others.
func (h *Handler) AddMember(c *gin.Context) {
	groupID := c.Param("id")
	if !h.requireMember(c, groupID) {
		return
	}

	var req addMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Resolve the target user by ID or email.
	var targetID string
	switch {
	case req.UserID != "":
		u, err := h.repo.GetUserByID(c, req.UserID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		targetID = u.ID
	case req.Email != "":
		u, err := h.repo.GetUserByEmail(c, strings.ToLower(req.Email))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
			return
		}
		targetID = u.ID
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id or email is required"})
		return
	}

	if err := h.repo.AddMember(c, groupID, targetID); err != nil {
		if errors.Is(err, repository.ErrAlreadyMember) {
			c.JSON(http.StatusConflict, gin.H{"error": "user is already a member"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not add member"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"group_id": groupID, "user_id": targetID})
}

// ListMembers returns all members of a group.
func (h *Handler) ListMembers(c *gin.Context) {
	groupID := c.Param("id")
	if !h.requireMember(c, groupID) {
		return
	}
	members, err := h.repo.ListMembers(c, groupID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not list members"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"members": members})
}
