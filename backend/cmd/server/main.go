package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/GetCart-Commerce/GetNote/backend/internal/auth"
	"github.com/GetCart-Commerce/GetNote/backend/internal/db"
	"github.com/GetCart-Commerce/GetNote/backend/internal/httpapi"
	"github.com/GetCart-Commerce/GetNote/backend/internal/notes"
)

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	ctx := context.Background()
	databaseURL := envOr("DATABASE_URL", "postgres://getnote:getnote@localhost:5440/getnote?sslmode=disable")
	port := envOr("PORT", "8081")

	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("database migration failed: %v", err)
	}

	authSvc := auth.NewService(pool)
	notesSvc := notes.NewService(pool)
	srv := httpapi.NewServer(httpapi.Config{
		AppURL:       envOr("APP_URL", "http://localhost:"+port),
		StaticDir:    envOr("STATIC_DIR", ""),
		CookieSecure: strings.EqualFold(envOr("COOKIE_SECURE", "false"), "true"),
	}, authSvc, notesSvc)

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("GetNote listening on http://localhost:%s", port)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
