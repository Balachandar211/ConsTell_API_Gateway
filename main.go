package main

import (
	"api-gateway/handlers"
	"api-gateway/middleware"
	"log"
	"os"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

var rdb *redis.Client
var gatewayAPIKey = os.Getenv("AUTH_TO_GATEWAY_KEY")
var AUTH_SERVICE_URL = os.Getenv("AUTH_SERVICE_URL")
var PROFILE_SERVICE_URL = os.Getenv("PROFILE_SERVICE_URL")
var DB_SERVICE_URL = os.Getenv("DB_SERVICE_URL")
var CHAT_SERVICE_URL = os.Getenv("CHAT_SERVICE_URL")
var LOCAL_IP = os.Getenv("LOCAL_IP")

func init() {
	if AUTH_SERVICE_URL == "" {
		AUTH_SERVICE_URL = "http://127.0.0.1:8000"
	}

	if PROFILE_SERVICE_URL == "" {
		PROFILE_SERVICE_URL = "http://127.0.0.1:4000"
	}

	if DB_SERVICE_URL == "" {
		DB_SERVICE_URL = "http://127.0.0.1:9000"
	}

	if CHAT_SERVICE_URL == "" {
		CHAT_SERVICE_URL = "http://127.0.0.1:7000"
	}

	if LOCAL_IP == "" {
		LOCAL_IP = "http://127.0.0.1:5173"
	}

}

func main() {

	opt, err := redis.ParseURL(os.Getenv("REDIS_CONSTELL_DB_URL"))
	if err != nil {
		log.Fatalf("failed to parse redis url: %v", err)
	}

	rdb = redis.NewClient(opt)

	router := gin.Default()

	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:5173", LOCAL_IP, "https://constell-puce.vercel.app"},
		AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Cookie", "Set-Cookie"},
		ExposeHeaders:    []string{"Set-Cookie"},
		AllowCredentials: true,
	}))

	router.SetTrustedProxies([]string{"127.0.0.1"})

	// Global middleware
	router.Use(middleware.PathGuardMiddleware())
	router.Use(middleware.TokenBlacklistMiddleware(rdb))
	router.Use(middleware.AuthMiddleware(rdb))
	router.Use(middleware.DualRateLimitMiddleware(rdb))
	router.Use(middleware.UserInjectMiddleware())

	router.GET("/gateway/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"health": "API Gateway is up and running"})
	})

	router.POST("/gateway/blacklist", handlers.BlacklistHandler(rdb, gatewayAPIKey))

	target_auth := AUTH_SERVICE_URL

	proxyHandler_auth, err := handlers.NewProxy(target_auth)

	if err != nil {
		log.Fatal(err)
	}

	router.Any("/auth/*path", func(c *gin.Context) {
		apiKey := os.Getenv("AUTH_SERVICE_API_KEY")
		c.Request.Header.Set("X-API-Key", apiKey)
		proxyHandler_auth(c)
	})

	target_profile := PROFILE_SERVICE_URL

	proxyHandler_profile, err := handlers.NewProxy(target_profile)

	if err != nil {
		log.Fatal(err)
	}

	router.Any("/profile/*path", func(c *gin.Context) {
		apiKey := os.Getenv("PROFILE_SERVICE_API_KEY")
		c.Request.Header.Set("X-API-Key", apiKey)
		proxyHandler_profile(c)
	})

	target_chat_db := DB_SERVICE_URL

	proxyHandler_chat_db, err := handlers.NewProxy(target_chat_db)

	if err != nil {
		log.Fatal(err)
	}

	router.Any("/chat_db/*path", func(c *gin.Context) {
		apiKey := os.Getenv("DB_SERVICE_API_KEY")
		c.Request.Header.Set("X-API-Key", apiKey)
		proxyHandler_chat_db(c)
	})

	target_chat := CHAT_SERVICE_URL

	proxyHandler_chat, err := handlers.NewProxy(target_chat)

	if err != nil {
		log.Fatal(err)
	}

	router.Any("/chat/*path", func(c *gin.Context) {
		apiKey := os.Getenv("CHAT_SERVICE_API_KEY")
		c.Request.Header.Set("X-API-Key", apiKey)
		proxyHandler_chat(c)
	})

	router.Run(":5000")
}
