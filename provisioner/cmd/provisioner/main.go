package main

import (
	"log"
	"net/http"
	"os"

	"github.com/ckad-practice/provisioner/internal/api"
	"github.com/ckad-practice/provisioner/internal/k8s"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := loadConfig()

	// Initialize Kubernetes client
	k8sClient, err := k8s.NewClient()
	if err != nil {
		log.Fatalf("Failed to create Kubernetes client: %v", err)
	}

	// Initialize handlers
	handler := api.NewHandler(k8sClient, cfg)

	// Setup router
	router := setupRouter(handler)

	log.Printf("Provisioner starting on port %s", cfg.ServerPort)
	if err := router.Run(":" + cfg.ServerPort); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

type Config struct {
	ServerPort          string
	DefaultTTLMinutes   int
	MaxPodsPerNamespace int
	MaxCPUPerNamespace  string
	MaxMemPerNamespace  string
}

func loadConfig() *Config {
	return &Config{
		ServerPort:          getEnv("SERVER_PORT", "8081"),
		DefaultTTLMinutes:   30,
		MaxPodsPerNamespace: 10,
		MaxCPUPerNamespace:  getEnv("MAX_CPU_PER_NAMESPACE", "2"),
		MaxMemPerNamespace:  getEnv("MAX_MEMORY_PER_NAMESPACE", "2Gi"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func setupRouter(handler *api.Handler) *gin.Engine {
	router := gin.Default()

	// Health check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	// Provisioner endpoints
	router.POST("/provision", handler.Provision)
	router.POST("/delete", handler.Delete)
	router.POST("/grade", handler.Grade)

	return router
}



