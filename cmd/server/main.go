package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"chatapp/internal/auth"
	"chatapp/internal/config"
	"chatapp/internal/db"
	"chatapp/internal/handlers"
	"chatapp/internal/repository"
	"chatapp/internal/storage"
	"chatapp/internal/ws"

	"github.com/redis/go-redis/v9"
)

func main() {
	cfg := config.Load()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Database.
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("db migrate: %v", err)
	}
	log.Println("migrations applied")

	// Redis: backplane for cross-instance WebSocket fan-out.
	redisOpt, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		log.Fatalf("parse redis url: %v", err)
	}
	rdb := redis.NewClient(redisOpt)
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("redis ping: %v", err)
	}
	defer rdb.Close()
	log.Println("connected to redis")

	// Google Cloud Storage (optional: server still runs without it, but
	// /uploads will return 503).
	var gcs *storage.GCS
	if g, err := storage.NewGCS(ctx, cfg); err != nil {
		log.Printf("WARNING: GCS unavailable, image uploads disabled: %v", err)
	} else {
		gcs = g
		defer gcs.Close()
	}

	tm := auth.NewTokenManager(cfg.JWTSecret)
	repo := repository.New(pool)
	hub := ws.NewHub()
	backplane := ws.NewBackplane(rdb, hub)

	// Deliver messages published by any instance to this instance's clients.
	go backplane.Run(ctx)

	h := handlers.New(repo, tm, gcs, hub, backplane)
	router := h.Router()

	// Graceful shutdown on SIGINT/SIGTERM.
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		log.Println("shutting down")
		cancel()
		_ = rdb.Close()
		pool.Close()
		os.Exit(0)
	}()

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := router.Run(addr); err != nil {
		log.Fatalf("server: %v", err)
	}
}
