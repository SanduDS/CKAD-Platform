package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ckad-practice/backend/internal/api"
	"github.com/ckad-practice/backend/internal/repository"
	"github.com/ckad-practice/backend/internal/service"
	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
)

func main() {
	// Load configuration
	cfg := loadConfig()

	// Initialize database
	db, err := initDatabase(cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Run migrations
	if err := runMigrations(db); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	// Initialize Redis
	rdb := initRedis(cfg)
	defer rdb.Close()

	// Initialize repositories
	repos := repository.NewRepositories(db)

	// Initialize services
	services := service.NewServices(repos, rdb, cfg.ProvisionerURL, cfg.JWTSecret, cfg.SessionTTL)

	// Initialize router
	router := setupRouter(services, cfg)

	// Create server
	srv := &http.Server{
		Addr:    ":" + cfg.ServerPort,
		Handler: router,
	}

	// Start server in goroutine
	go func() {
		log.Printf("Server starting on port %s", cfg.ServerPort)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited")
}

type Config struct {
	ServerPort     string
	PostgresHost   string
	PostgresPort   string
	PostgresUser   string
	PostgresPass   string
	PostgresDB     string
	RedisHost      string
	RedisPort      string
	ProvisionerURL string
	JWTSecret      string
	SessionTTL     time.Duration
}

func loadConfig() *Config {
	ttlMinutes := getEnv("SESSION_TTL_MINUTES", "30")
	ttl, _ := time.ParseDuration(ttlMinutes + "m")

	return &Config{
		ServerPort:     getEnv("SERVER_PORT", "8080"),
		PostgresHost:   getEnv("POSTGRES_HOST", "localhost"),
		PostgresPort:   getEnv("POSTGRES_PORT", "5432"),
		PostgresUser:   getEnv("POSTGRES_USER", "ckaduser"),
		PostgresPass:   getEnv("POSTGRES_PASSWORD", "ckadpass123"),
		PostgresDB:     getEnv("POSTGRES_DB", "ckadplatform"),
		RedisHost:      getEnv("REDIS_HOST", "localhost"),
		RedisPort:      getEnv("REDIS_PORT", "6379"),
		ProvisionerURL: getEnv("PROVISIONER_URL", "http://localhost:8081"),
		JWTSecret:      getEnv("JWT_SECRET", "dev-secret-change-in-prod"),
		SessionTTL:     ttl,
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func initDatabase(cfg *Config) (*sql.DB, error) {
	dsn := "host=" + cfg.PostgresHost +
		" port=" + cfg.PostgresPort +
		" user=" + cfg.PostgresUser +
		" password=" + cfg.PostgresPass +
		" dbname=" + cfg.PostgresDB +
		" sslmode=disable"

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}

	// Test connection
	if err := db.Ping(); err != nil {
		return nil, err
	}

	// Configure pool
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	return db, nil
}

func initRedis(cfg *Config) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr: cfg.RedisHost + ":" + cfg.RedisPort,
	})
}

func runMigrations(db *sql.DB) error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id UUID PRIMARY KEY,
			email VARCHAR(255) UNIQUE NOT NULL,
			password_hash VARCHAR(255) NOT NULL,
			name VARCHAR(255),
			created_at TIMESTAMP DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS labs (
			id UUID PRIMARY KEY,
			slug VARCHAR(100) UNIQUE NOT NULL,
			title VARCHAR(255) NOT NULL,
			description TEXT,
			difficulty VARCHAR(20),
			category VARCHAR(50),
			time_limit_minutes INT DEFAULT 30,
			template_yaml TEXT NOT NULL,
			grader_checks JSONB NOT NULL,
			created_at TIMESTAMP DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id UUID PRIMARY KEY,
			user_id UUID REFERENCES users(id),
			lab_id UUID,
			namespace VARCHAR(100) NOT NULL,
			status VARCHAR(20) DEFAULT 'active',
			started_at TIMESTAMP DEFAULT NOW(),
			expires_at TIMESTAMP NOT NULL,
			kubeconfig_token TEXT,
			ai_generated BOOLEAN DEFAULT FALSE
		)`,
		`CREATE TABLE IF NOT EXISTS submissions (
			id UUID PRIMARY KEY,
			session_id UUID REFERENCES sessions(id),
			submitted_at TIMESTAMP DEFAULT NOW(),
			score INT,
			max_score INT,
			passed BOOLEAN,
			feedback JSONB,
			grader_job_name VARCHAR(100)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_status ON sessions(status)`,
		`CREATE INDEX IF NOT EXISTS idx_submissions_session_id ON submissions(session_id)`,
	}

	for _, migration := range migrations {
		if _, err := db.Exec(migration); err != nil {
			return err
		}
	}

	return nil
}

func setupRouter(services *service.Services, cfg *Config) *gin.Engine {
	router := gin.Default()

	// CORS middleware
	router.Use(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	// Health check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "healthy"})
	})

	// API routes
	apiGroup := router.Group("/api")
	{
		// Auth routes
		auth := apiGroup.Group("/auth")
		{
			auth.POST("/register", api.NewAuthHandler(services.Auth).Register)
			auth.POST("/login", api.NewAuthHandler(services.Auth).Login)
		}

		// Protected routes
		protected := apiGroup.Group("")
		protected.Use(api.AuthMiddleware(cfg.JWTSecret))
		{
			// Labs
			labs := protected.Group("/labs")
			{
				labHandler := api.NewLabHandler(services.Lab)
				labs.GET("", labHandler.List)
				labs.GET("/:id", labHandler.Get)
			}

			// Sessions
			sessions := protected.Group("/sessions")
			{
				sessionHandler := api.NewSessionHandler(services.Session)
				sessions.POST("", sessionHandler.Create)
				sessions.GET("/:id", sessionHandler.Get)
				sessions.POST("/:id/submit", sessionHandler.Submit)
				sessions.GET("/:id/result", sessionHandler.GetResult)
				sessions.DELETE("/:id", sessionHandler.Delete)
			}

			// AI-powered sessions
			ai := protected.Group("/ai")
			{
				aiHandler := api.NewAISessionHandler(services.AI, services.Session)
				ai.GET("/status", aiHandler.GetStatus)
				ai.POST("/session", aiHandler.CreateAISession)
			}
		}
	}

	// WebSocket terminal
	router.GET("/ws/terminal/:session_id", api.NewTerminalHandler(services.Session).HandleWebSocket)

	return router
}


