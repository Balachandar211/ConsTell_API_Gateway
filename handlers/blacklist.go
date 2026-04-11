package handlers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

func BlacklistHandler(rdb *redis.Client, gatewayAPIKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		apiKey := c.GetHeader("x-auth-to-gateway-key")
		if apiKey != gatewayAPIKey {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		var req struct {
			Token string `json:"access_token"`
		}
		if err := c.BindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
			return
		}

		ttl := 15 * time.Minute
		err := rdb.Set(ctx, fmt.Sprintf("blacklist:%s", req.Token), "true", ttl).Err()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to blacklist access token"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "access token blacklisted"})
	}
}
