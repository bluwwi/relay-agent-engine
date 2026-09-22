package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	WorkspaceRoot string
	NotifierURL   string
	DatabaseURL   string
	RabbitMQURL   string
	RedisURL      string

	// my deepseek model key :) & my wallet -> -1$ -1$ -1$...
	DeepSeekAPIKey  string
	DeepSeekBaseURL string

	WorkerID    string
	WorkerTiers []string

	Lease     time.Duration
	Heartbeat time.Duration

	MaxAttempts int
	MaxChildren int
	MaxTurns    int
	MaxDepth    int

	// semaphore
	SemLimitFlash int
	SemLimitPro   int
	SemTTL        time.Duration

	ClaimReclaim time.Duration
	StuckPending time.Duration

	RunTokenBudget   int
	EstTokensPerTask int

	HTTPAddr string
}

func (c Config) SemLimit(tier string) int {
	if tier == "pro" {
		return c.SemLimitPro
	}
	return c.SemLimitFlash
}

func Load() (Config, error) {
	c := Config{WorkspaceRoot: env("WORKSPACE_ROOT", "./.workspace"), NotifierURL: env("NOTIFIER_URL", "http://127.0.0.1:8090"),
		DatabaseURL: env("DATABASE_URL", ""),
		RabbitMQURL: env("RABBITMQ_URL", ""),
		RedisURL:    env("REDIS_URL", ""),

		DeepSeekAPIKey:  env("DEEPSEEK_API_KEY", ""),
		DeepSeekBaseURL: env("DEEPSEEK_BASE_URL", "https://api.deepseek.com"),

		WorkerID:    env("WORKER_ID", ""),
		WorkerTiers: list(env("WORKER_TIERS", "flash,pro")),

		Lease:     secs("LEASE_SECONDS", 90),
		Heartbeat: secs("HEARTBEAT_SECONDS", 20),

		MaxAttempts: num("MAX_ATTEMPTS", 3),
		MaxChildren: num("MAX_CHILDREN", 5),
		MaxTurns:    num("MAX_TURNS", 12),
		MaxDepth:    num("MAX_DEPTH", 3),

		SemLimitFlash: num("SEM_LIMIT_FLASH", 32),
		SemLimitPro:   num("SEM_LIMIT_PRO", 8),
		SemTTL:        secs("SEM_TTL_SECONDS", 300),

		ClaimReclaim: secs("CLAIM_RECLAIM_SECONDS", 120),
		StuckPending: secs("STUCK_PENDING_SECONDS", 180),

		RunTokenBudget:   num("RUN_TOKEN_BUDGET", 200000),
		EstTokensPerTask: num("EST_TOKENS_PER_TASK", 8000),

		HTTPAddr: env("HTTP_ADDR", "127.0.0.1:8080"),
	}
	if err := c.validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// validator for envs
func (c Config) validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if c.Lease <= 0 {
		return fmt.Errorf("LEASE_SECONDS must be positive")
	}
	if c.Heartbeat <= 0 {
		return fmt.Errorf("HEARTBEAT_SECONDS must be positive")
	}
	if c.Heartbeat >= c.Lease {
		return fmt.Errorf("HEARTBEAT_SECONDS (%s) must be well under LEASE_SECONDS (%s)",
			c.Heartbeat, c.Lease)
	}
	// below 2x the lease, the stuck-pending reaper races live dispatches
	if c.StuckPending < 2*c.Lease {
		return fmt.Errorf("STUCK_PENDING_SECONDS (%s) must be >= 2x LEASE_SECONDS (%s)",
			c.StuckPending, c.Lease)
	}
	if c.SemTTL < c.Lease {
		return fmt.Errorf("SEM_TTL_SECONDS (%s) should be at least LEASE_SECONDS (%s)",
			c.SemTTL, c.Lease)
	}
	for _, t := range c.WorkerTiers {
		if t != "flash" && t != "pro" {
			return fmt.Errorf("WORKER_TIERS: unknown tier %q (want flash or pro)", t)
		}
	}
	if c.MaxAttempts < 1 || c.MaxChildren < 1 || c.MaxDepth < 0 || c.MaxTurns < 1 || c.EstTokensPerTask < 1 {
		return fmt.Errorf("invalid task limits or token estimate")
	}
	if c.ClaimReclaim <= 0 {
		return fmt.Errorf("CLAIM_RECLAIM_SECONDS must be positive")
	}
	if c.RunTokenBudget <= 0 {
		return fmt.Errorf("RUN_TOKEN_BUDGET must be positive")
	}
	return nil
}

// READS ENVs
func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func num(key string, def int) int {
	if v, err := strconv.Atoi(env(key, "")); err == nil {
		return v
	}
	return def
}

func secs(key string, def int) time.Duration {
	return time.Duration(num(key, def)) * time.Second
}

func list(v string) []string {
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
