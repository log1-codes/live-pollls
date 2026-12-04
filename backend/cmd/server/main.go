// Command server starts the live-poll API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"live-poll/backend/internal/config"
	"live-poll/backend/internal/db"
	"live-poll/backend/internal/handlers"
	"live-poll/backend/internal/httpx"
	"live-poll/backend/internal/middleware"
	"live-poll/backend/internal/realtime"
	"live-poll/backend/internal/services"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	mongoClient, err := db.ConnectMongo(cfg.MongoURI)
	if err != nil {
		return fmt.Errorf("connect mongo: %w", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.DisconnectMongo(ctx, mongoClient); err != nil {
			log.Printf("mongo shutdown: %v", err)
		}
	}()

	redisClient, err := db.ConnectRedis(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("connect redis: %w", err)
	}
	defer func() {
		if err := db.DisconnectRedis(redisClient); err != nil {
			log.Printf("redis shutdown: %v", err)
		}
	}()

	userRepository := db.NewUserRepository(mongoClient, cfg.MongoDB)
	pollRepository := db.NewPollRepository(mongoClient, cfg.MongoDB)
	voteRepository := db.NewVoteRepository(mongoClient, cfg.MongoDB)

	indexCtx, cancelIndex := context.WithTimeout(context.Background(), 5*time.Second)
	if err := userRepository.EnsureIndexes(indexCtx); err != nil {
		// Keep serving so /health can report the outage; repository writes
		// retry index creation before inserting.
		log.Printf("warning: could not ensure user indexes at startup: %v", err)
	}
	if err := pollRepository.EnsureIndexes(indexCtx); err != nil {
		log.Printf("warning: could not ensure poll indexes at startup: %v", err)
	}
	if err := voteRepository.EnsureIndexes(indexCtx); err != nil {
		log.Printf("warning: could not ensure vote indexes at startup: %v", err)
	}
	cancelIndex()

	tokens := services.NewTokenService(cfg.JWTSecret)
	authService := services.NewAuthService(userRepository, tokens)
	authHandler := handlers.NewAuthHandler(authService)

	pollCountStore := db.NewPollCountStore(redisClient)
	pollService := services.NewPollService(pollRepository, pollCountStore)
	pollHandler := handlers.NewPollHandler(pollService)

	voteService := services.NewVoteService(
		pollRepository,
		pollCountStore,
		voteRepository,
		db.NewRateLimiter(redisClient),
	)
	voteHandler := handlers.NewVoteHandler(voteService)

	realtimeHub := realtime.NewHub(redisClient, pollCountStore, db.NewPollViewerStore(redisClient))
	realtimeHandler := handlers.NewRealtimeHandler(realtimeHub, pollService, cfg.CORSOrigin)

	router := gin.New()
	router.Use(gin.Logger(), middleware.Recovery(), middleware.CORS(cfg.CORSOrigin))

	healthHandler := handlers.NewHealthHandler(mongoClient, redisClient)
	router.GET("/health", healthHandler.Check)
	router.GET("/ws/polls/:id", realtimeHandler.Watch)
	router.NoRoute(func(c *gin.Context) {
		httpx.RespondError(c, http.StatusNotFound, "not_found", "route not found")
	})

	api := router.Group("/api")
	auth := api.Group("/auth")
	auth.POST("/signup", authHandler.Signup)
	auth.POST("/login", authHandler.Login)
	auth.GET("/me", middleware.AuthRequired(tokens), authHandler.Me)

	polls := api.Group("/polls")
	polls.POST("", middleware.AuthRequired(tokens), pollHandler.Create)
	polls.GET("/mine", middleware.AuthRequired(tokens), pollHandler.Mine)
	polls.GET("/:id", pollHandler.Get)
	polls.POST("/:id/vote", middleware.OptionalAuth(tokens), voteHandler.Vote)
	polls.PATCH("/:id/close", middleware.AuthRequired(tokens), pollHandler.Close)
	polls.DELETE("/:id", middleware.AuthRequired(tokens), pollHandler.Delete)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("API listening on :%s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	// Block until the process receives SIGINT/SIGTERM or the server fails.
	shutdownSignal, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErr:
		return fmt.Errorf("serve: %w", err)
	case <-shutdownSignal.Done():
		log.Print("shutdown signal received")
	}

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	log.Print("server stopped")
	return nil
}
