package main

import (
	"api-gateway/handlers"
	"log"

	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()

	r.GET("/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "API Gateway is alive"})
	})

	target := "http://127.0.0.1:8000"

	proxyHandler, err := handlers.NewProxy(target)

	if err != nil {
		log.Fatal(err)
	}

	r.Any("/auth/*path", proxyHandler)

	r.Run(":5000")
}
