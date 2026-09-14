package config

import (
	"strings"
	"testing"
	"time"
)

var envKeys = []string{
	"DATABASE_URL", "RABBITMQ_URL", "REDIS_URL",
	"DEEPSEEK_API_KEY", "DEEPSEEK_BASE_URL",
	"WORKER_ID", "WORKER_TIERS",
	"LEASE_SECONDS", "HEARTBEAT_SECONDS",
	"MAX_ATTEMPTS", "MAX_CHILDREN", "MAX_TURNS", "MAX_DEPTH",
	"SEM_LIMIT_FLASH", "SEM_LIMIT_PRO", "SEM_TTL_SECONDS",
	"CLAIM_RECLAIM_SECONDS", "STUCK_PENDING_SECONDS",
	"RUN_TOKEN_BUDGET", "EST_TOKENS_PER_TASK",
	"WORKSPACE_ROOT", "HTTP_ADDR",
}

func cleanEnv(t *testing.T) {
	t.Helper()
	for _, k := range envKeys {
		t.Setenv(k, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	cleanEnv(t)
	t.Setenv("DATABASE_URL", "postgres://dae:dae@localhost:5433/dae?sslmode=disable")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"HTTPAddr", cfg.HTTPAddr, "127.0.0.1:8080"},
		{"Lease", cfg.Lease, 90 * time.Second},
		{"Heartbeat", cfg.Heartbeat, 20 * time.Second},
		{"MaxAttempts", cfg.MaxAttempts, 3},
		{"MaxChildren", cfg.MaxChildren, 5},
		{"MaxTurns", cfg.MaxTurns, 12},
		{"MaxDepth", cfg.MaxDepth, 3},
		{"SemLimitFlash", cfg.SemLimitFlash, 32},
		{"SemLimitPro", cfg.SemLimitPro, 8},
		{"SemTTL", cfg.SemTTL, 300 * time.Second},
		{"ClaimReclaim", cfg.ClaimReclaim, 120 * time.Second},
		{"StuckPending", cfg.StuckPending, 180 * time.Second},
		{"RunTokenBudget", cfg.RunTokenBudget, 200000},
		{"EstTokensPerTask", cfg.EstTokensPerTask, 8000},
		{"WorkspaceRoot", cfg.WorkspaceRoot, "./.workspace"},
		{"DeepSeekBaseURL", cfg.DeepSeekBaseURL, "https://api.deepseek.com"},
		{"Tiers", strings.Join(cfg.WorkerTiers, ","), "flash,pro"},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if cfg.SemLimit("pro") != 8 || cfg.SemLimit("flash") != 32 {
		t.Errorf("SemLimit: pro=%d flash=%d", cfg.SemLimit("pro"), cfg.SemLimit("flash"))
	}
}

func TestLoadOverrides(t *testing.T) {
	cleanEnv(t)
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("HTTP_ADDR", ":9090")
	t.Setenv("LEASE_SECONDS", "30")
	t.Setenv("HEARTBEAT_SECONDS", "5")
	t.Setenv("STUCK_PENDING_SECONDS", "60")
	t.Setenv("SEM_TTL_SECONDS", "30")
	t.Setenv("WORKER_TIERS", " pro , flash ")
	t.Setenv("RUN_TOKEN_BUDGET", "5000")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":9090" || cfg.Lease != 30*time.Second || cfg.Heartbeat != 5*time.Second {
		t.Fatalf("unexpected overrides: %+v", cfg)
	}
	if strings.Join(cfg.WorkerTiers, ",") != "pro,flash" {
		t.Fatalf("tiers = %v", cfg.WorkerTiers)
	}
	if cfg.RunTokenBudget != 5000 {
		t.Fatalf("budget = %d", cfg.RunTokenBudget)
	}
}

func TestLoadValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "missing database url",
			env:  map[string]string{},
			want: "DATABASE_URL",
		},
		{
			name: "heartbeat not under lease",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "LEASE_SECONDS": "20", "HEARTBEAT_SECONDS": "20"},
			want: "HEARTBEAT_SECONDS",
		},
		{
			name: "heartbeat above lease",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "LEASE_SECONDS": "20", "HEARTBEAT_SECONDS": "30"},
			want: "HEARTBEAT_SECONDS",
		},
		{
			name: "stuck pending too low",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "LEASE_SECONDS": "90", "HEARTBEAT_SECONDS": "20", "STUCK_PENDING_SECONDS": "100"},
			want: "STUCK_PENDING_SECONDS",
		},
		{
			name: "sem ttl below lease",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "LEASE_SECONDS": "90", "HEARTBEAT_SECONDS": "20", "STUCK_PENDING_SECONDS": "180", "SEM_TTL_SECONDS": "10"},
			want: "SEM_TTL_SECONDS",
		},
		{
			name: "unknown tier",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "WORKER_TIERS": "flash,ultra"},
			want: "unknown tier",
		},
		{
			name: "zero budget",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "RUN_TOKEN_BUDGET": "0"},
			want: "RUN_TOKEN_BUDGET",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cleanEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			_, err := Load()
			if err == nil {
				t.Fatalf("Load succeeded, want error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %q, want it to mention %q", err, tc.want)
			}
		})
	}
}
