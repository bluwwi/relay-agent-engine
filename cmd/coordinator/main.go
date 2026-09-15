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

	"relay-agent-engine/internal/config"
	"relay-agent-engine/internal/coord"
	"relay-agent-engine/internal/store"
)

func newMux(runs coord.RunCreator, workers coord.WorkerReader, heartbeat time.Duration, workspaceRoot string, budget int) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("POST /runs", coord.RunsHandler(runs, workspaceRoot, budget))
	mux.Handle("GET /cluster", coord.ClusterHandler(workers, heartbeat))
	return mux
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: newMux(db, db, cfg.Heartbeat, cfg.WorkspaceRoot, cfg.RunTokenBudget),
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("coordinator listening on %s", cfg.HTTPAddr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
