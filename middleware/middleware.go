package middleware

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/dgrijalva/jwt-go"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"
)

var setRateLimitScript = redis.NewScript(`
    local current = redis.call("INCR", KEYS[1])
    if current == 1 then
        redis.call("EXPIRE", KEYS[1], ARGV[1])
    end
    return current
`)

var jwtSecret = []byte(os.Getenv("HASH_SECRET_KEY"))
var (
	anonLimiters = make(map[string]*rate.Limiter)
	userLimiters = make(map[string]*rate.Limiter)
	mu           sync.Mutex
)

func PathGuardMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		if strings.HasPrefix(path, "/auth/") || strings.HasPrefix(path, "/profile/") || strings.HasPrefix(path, "/gateway/") || strings.HasPrefix(path, "/chat_db/") || strings.HasPrefix(path, "/chat/") {
			c.Next()
			return
		}

		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{
			"error": "requested path " + path + " not found",
		})
	}
}

func GetPathType(path string) bool {
	if strings.HasPrefix(path, "/auth/signup") ||
		strings.HasPrefix(path, "/auth/session/login") ||
		strings.HasPrefix(path, "/auth/password/reset/request") ||
		strings.HasPrefix(path, "/auth/password/reset/change") ||
		strings.HasPrefix(path, "/auth/health") ||
		strings.HasPrefix(path, "/profile/health") ||
		strings.HasPrefix(path, "/gateway/blacklist") ||
		strings.HasPrefix(path, "/auth/session/refresh") ||
		strings.HasPrefix(path, "/gateway/health") {
		// These are public endpoints that don't require auth or user-based rate limiting
		return true
	}
	// All other paths are considered protected
	return false
}

func TokenBlacklistMiddleware(rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		accessToken := c.GetHeader("Authorization")
		if accessToken != "" {
			val, err := rdb.Get(c.Request.Context(), fmt.Sprintf("blacklist:%s", accessToken)).Result()
			if err == nil && val == "true" {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "access token revoked"})
				return
			}
		}
		c.Next()
	}
}

func GetAccessToken(c *gin.Context) string {
	authHeader := c.GetHeader("Authorization")
	if authHeader != "" {
		return strings.TrimPrefix(authHeader, "Bearer ")
	}

	subProtocols := c.GetHeader("Sec-WebSocket-Protocol")
	if subProtocols != "" {
		parts := strings.Split(subProtocols, ",")

		if len(parts) == 2 && strings.TrimSpace(parts[0]) == "access_token" {
			return strings.TrimSpace(parts[1])
		}
	}

	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
	return ""
}

func ParseToken(tokenStr string) (*jwt.Token, error) {
	token, err := jwt.Parse(tokenStr, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return jwtSecret, nil
	})
	return token, err
}

func AuthMiddleware(rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {

		path := c.Request.URL.Path

		if GetPathType(path) {
			c.Next()
			return
		}

		tokenStr := GetAccessToken(c)

		val, err := rdb.Get(c.Request.Context(), fmt.Sprintf("blacklist:%s", tokenStr)).Result()
		if err == nil && val == "true" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "access token revoked"})
			return
		}

		token, err := ParseToken(tokenStr)
		fmt.Print(err)

		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid access token"})
			return
		}

		c.Next()
	}
}

func getLimiter(store map[string]*rate.Limiter, key string, r rate.Limit, b int) *rate.Limiter {
	mu.Lock()
	defer mu.Unlock()

	limiter, exists := store[key]
	if !exists {
		limiter = rate.NewLimiter(r, b)
		store[key] = limiter
	}
	return limiter
}

func GetUsername(tokenString string) (string, error) {
	if len(jwtSecret) == 0 {
		log.Fatal("JWT_SECRET not set")
	}

	token, err := ParseToken(tokenString)

	if err != nil {
		log.Fatalf("failed to parse token: %v", err)
	}

	if claims, ok := token.Claims.(jwt.MapClaims); ok && token.Valid {
		return claims["sub"].(string), nil
	} else {
		return "", fmt.Errorf("invalid token")
	}
}

func DualRateLimitMiddleware(rdb *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		path := c.Request.URL.Path

		if GetPathType(path) {

			ip := c.ClientIP()
			key := fmt.Sprintf("ratelimit:anon:%s", ip)

			count, _ := setRateLimitScript.Run(c.Request.Context(), rdb, []string{key}, 60).Int64()

			if count > 30 { // allow 30 requests/min per IP
				c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests (anon)"})
				return
			}
			c.Next()
			return
		}

		// Protected endpoints: rate limit per username (from JWT claims)
		tokenStr := GetAccessToken(c)
		if tokenStr == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing token"})
			return
		}
		tokenStr = strings.TrimPrefix(tokenStr, "Bearer ")

		username, err := GetUsername(tokenStr)
		if err != nil || username == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}

		key := fmt.Sprintf("ratelimit:user:%s", username)
		count, _ := setRateLimitScript.Run(c.Request.Context(), rdb, []string{key}, 60).Int64()

		if count > 60 { // allow 60 requests/min per user
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests (user)"})
			return
		}

		c.Next()
	}
}

func UserInjectMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {

		path := c.Request.URL.Path
		if GetPathType(path) {
			c.Next()
			return
		}

		tokenStr := GetAccessToken(c)
		username, err := GetUsername(tokenStr)
		if err != nil || username == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid access token"})
			return
		}

		c.Request.Header.Set("x-user-name", username)

		c.Next()
	}
}
