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

	"relay-agent-engine/internal/broker"
	"relay-agent-engine/internal/config"
	"relay-agent-engine/internal/coord"
	"relay-agent-engine/internal/store"
)

func newMux(runs coord.RunCreator, runReader coord.RunReader, workers coord.WorkerReader, heartbeat time.Duration, budget int) *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("POST /runs", coord.RunsHandler(runs, budget))
	mux.Handle("GET /runs/{id}", coord.RunHandler(runReader))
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

	queue, err := broker.Open(cfg.RabbitMQURL)
	if err != nil {
		log.Fatal(err)
	}
	defer queue.Close()

	// The outbox relay ships rows written by CreateRun to RabbitMQ and only
	// deletes them after the broker confirms.
	relay := coord.OutboxRelay{
		Store:             db,
		Publisher:         queue,
		IsConnectionError: broker.IsConnectionError,
		Logger:            log.Default(),
	}
	go relay.Run(ctx)
	go func() {
		ticker := time.NewTicker(cfg.Heartbeat)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := db.Recover(ctx, cfg.StuckPending, store.Limits{MaxAttempts: cfg.MaxAttempts}); err != nil {
					log.Printf("task recovery: %v", err)
				}
			}
		}
	}()

	// Results come back on their own queue and are applied to Postgres by a
	// single applier goroutine.
	results, err := queue.Consume(broker.ResultsQueue)
	if err != nil {
		log.Fatal(err)
	}
	applier := coord.ResultApplier{Limits: store.Limits{MaxDepth: cfg.MaxDepth, MaxTurns: cfg.MaxTurns, MaxChildren: cfg.MaxChildren, MaxAttempts: cfg.MaxAttempts, Estimate: cfg.EstTokensPerTask}, Store: db, Logger: log.Default()}
	go func() {
		for delivery := range results {
			applier.Apply(ctx, broker.Delivery{Delivery: delivery})
		}
	}()

	mux := newMux(db, db, db, cfg.Heartbeat, cfg.RunTokenBudget)
	coord.RegisterInspection(mux, db)
	mux.Handle("POST /tasks/{id}/replay", coord.ReplayHandler(db))
	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: mux,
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
