package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/omareloui/skrewscore/internal/handlers"
	"github.com/omareloui/skrewscore/internal/router"
	"github.com/omareloui/skrewscore/internal/store"
)

// commit is set at build time (-ldflags "-X main.commit=<sha>") and served by /health.
var commit = "dev"

func main() {
	// .env is for local runs; in production the environment is set by the task.
	_ = godotenv.Load()

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data/skrewscore.db"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		addr = ":" + port
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, dbPath)
	if err != nil {
		log.Fatalf("open %s: %v", dbPath, err)
	}
	defer db.Close()
	handlers.DB = db
	handlers.Commit = commit

	srv := &http.Server{
		Addr:              addr,
		Handler:           http.HandlerFunc(router.Router),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() {
		log.Printf("Skrew scorer running on %s (commit %s)", addr, commit)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		log.Println("shutting down")
		// Preview websockets are hijacked and not waited for; they end with the process.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Println("shutdown:", err)
		}
	}
}
