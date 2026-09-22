package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"

	"relay-agent-engine/internal/broker"
	"relay-agent-engine/internal/config"
	"relay-agent-engine/internal/llm"
	"relay-agent-engine/internal/store"
	"relay-agent-engine/internal/tools"
	"relay-agent-engine/internal/worker"
)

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

	var inFlight atomic.Int32
	// One processing slot matches the worker's small prefetch; heartbeats read
	// the live inFlight counter so the coordinator can see busy workers.
	slot := make(chan struct{}, 1)
	heartbeats := make(chan error, 1)
	go func() {
		heartbeats <- worker.RunHeartbeats(ctx, db, cfg.WorkerID, cfg.WorkerTiers, func() int { return int(inFlight.Load()) }, cfg.Heartbeat)
	}()

	var provider llm.Model = llm.NewScripted(nil, nil)
	if cfg.DeepSeekAPIKey != "" {
		provider = llm.NewDeepSeek(cfg.DeepSeekAPIKey, cfg.DeepSeekBaseURL)
	}
	registry := tools.Registry{Tools: append(tools.Files(cfg.WorkspaceRoot), tools.Notify(cfg.NotifierURL)), Ledger: store.Effects{Store: db, Reclaim: cfg.ClaimReclaim}}
	processor := worker.Processor{
		Tools: registry, Journal: db, MaxTurns: cfg.MaxTurns,
		Store:             db,
		Publisher:         queue,
		Model:             provider,
		WorkerID:          cfg.WorkerID,
		Lease:             cfg.Lease,
		HeartbeatInterval: cfg.Heartbeat,
		InFlight:          &inFlight,
		Slot:              slot,
		Logger:            log.Default(),
	}
	for _, tier := range cfg.WorkerTiers {
		deliveries, err := queue.Consume("tasks." + tier)
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			for delivery := range deliveries {
				processor.Handle(ctx, broker.Delivery{Delivery: delivery})
			}
		}()
	}

	select {
	case err := <-heartbeats:
		if err != nil {
			log.Fatal(err)
		}
	case <-ctx.Done():
	}
}
