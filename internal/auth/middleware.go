package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// contextUserKey is the gin context key under which the authenticated user ID
// is stored.
const contextUserKey = "user_id"

// Middleware returns a gin handler that authenticates requests via a Bearer
// JWT (Authorization header) or, as a fallback for WebSocket clients that
// cannot set headers, a ?token= query parameter.
func Middleware(tm *TokenManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c.GetHeader("Authorization"))
		if token == "" {
			token = c.Query("token")
		}
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing auth token"})
			return
		}
		userID, err := tm.Parse(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid auth token"})
			return
		}
		c.Set(contextUserKey, userID)
		c.Next()
	}
}

// UserID returns the authenticated user ID from the gin context.
func UserID(c *gin.Context) string {
	v, _ := c.Get(contextUserKey)
	s, _ := v.(string)
	return s
}

func bearerToken(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return strings.TrimSpace(parts[1])
	}
	return ""
}
