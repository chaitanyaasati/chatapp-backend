package handlers

import (
	"net/http"

	"chatapp/internal/auth"

	"github.com/gin-gonic/gin"
)

type createGroupRequest struct {
	Name string `json:"name" binding:"required"`
}

// CreateGroup creates a group owned by the caller (feature #1).
func (h *Handler) CreateGroup(c *gin.Context) {
	var req createGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	g, err := h.repo.CreateGroup(c, req.Name, auth.UserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not create group"})
		return
	}
	c.JSON(http.StatusCreated, g)
}

// ListGroups returns every group the caller belongs to, each with its last
// message preview/timestamp (feature #6).
func (h *Handler) ListGroups(c *gin.Context) {
	groups, err := h.repo.ListGroupsForUser(c, auth.UserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not list groups"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"groups": groups})
}

// Freeze marks a group frozen so members can no longer post (feature #4).
// Owner-only.
func (h *Handler) Freeze(c *gin.Context) {
	h.setFrozen(c, true)
}

// Unfreeze re-enables posting. Owner-only.
func (h *Handler) Unfreeze(c *gin.Context) {
	h.setFrozen(c, false)
}

func (h *Handler) setFrozen(c *gin.Context, frozen bool) {
	groupID := c.Param("id")
	group, err := h.repo.GetGroup(c, groupID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "group not found"})
		return
	}
	if group.OwnerID != auth.UserID(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "only the group owner can freeze/unfreeze"})
		return
	}
	if err := h.repo.SetFrozen(c, groupID, frozen); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not update group"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": groupID, "is_frozen": frozen})
}

// requireMember loads a group and verifies the caller is a member. It writes an
// error response and returns ok=false if not.
func (h *Handler) requireMember(c *gin.Context, groupID string) (ok bool) {
	if _, err := h.repo.GetGroup(c, groupID); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "group not found"})
		return false
	}
	isMember, err := h.repo.IsMember(c, groupID, auth.UserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "membership check failed"})
		return false
	}
	if !isMember {
		c.JSON(http.StatusForbidden, gin.H{"error": "you are not a member of this group"})
		return false
	}
	return true
}
