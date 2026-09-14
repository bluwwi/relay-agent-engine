-- an enum makes an invalid status impossible to insert, even from psql.
CREATE TYPE run_status AS ENUM ('active', 'completed', 'failed');

-- if failed -> pending (retry) -> dead (it is done intentionally)
CREATE TYPE task_status AS ENUM ('pending', 'running', 'blocked', 'completed', 'dead');

-- A run is one submitted goal. Token budget columns implement reservations:
--   remaining = total - used - (reservations held by unfinished children) :)
CREATE TABLE runs (
  id                      UUID PRIMARY KEY,
  goal                    TEXT NOT NULL,
  status                  run_status NOT NULL DEFAULT 'active',
  token_budget_total      INT NOT NULL,
  token_budget_remaining  INT NOT NULL,
  tokens_used             INT NOT NULL DEFAULT 0,
  next_seq                BIGINT NOT NULL DEFAULT 0,
  submitted_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
  completed_at            TIMESTAMPTZ  -- NULL until the run reaches a terminal state
);

CREATE TABLE tasks (
  id                UUID PRIMARY KEY,
  run_id            UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
  parent_id         UUID REFERENCES tasks(id),
  spawn_seq         INT,
  child_index       INT,
  prompt            TEXT NOT NULL,
  status            task_status NOT NULL DEFAULT 'pending',
  attempt           INT NOT NULL DEFAULT 0,
  depth             INT NOT NULL DEFAULT 0,
  pending_children  INT NOT NULL DEFAULT 0,
  model_tier        TEXT NOT NULL,
  assigned_worker   TEXT,
  lease_expires_at  TIMESTAMPTZ,
  result            TEXT,
  error             TEXT,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE outbox (
  id           BIGSERIAL PRIMARY KEY,
  routing_key  TEXT NOT NULL,
  task_id      UUID NOT NULL,
  payload      JSONB NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE events (
  id          BIGSERIAL,
  run_id      UUID NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
  seq         BIGINT NOT NULL,
  type        TEXT NOT NULL,
  payload     JSONB NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (run_id, seq)
);
CREATE UNIQUE INDEX events_id_key ON events (id);

CREATE TABLE task_events (
  task_id      UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
  seq          INT NOT NULL,
  kind         TEXT NOT NULL,
  request_hash TEXT NOT NULL,           -- SHA-256
  request      JSONB NOT NULL,
  result       JSONB,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (task_id, seq)
);

CREATE TABLE tool_calls (
  idem_key    TEXT PRIMARY KEY,
  run_id      UUID NOT NULL,
  task_id     UUID NOT NULL,
  step_seq    INT NOT NULL,
  tool_name   TEXT NOT NULL,
  args_hash   TEXT NOT NULL,
  claimed_by  TEXT NOT NULL,
  claimed_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  result      JSONB,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE workers (
  id              TEXT PRIMARY KEY,
  tiers           TEXT[] NOT NULL,
  in_flight       INT NOT NULL DEFAULT 0,
  last_heartbeat  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX tasks_run_id_idx ON tasks (run_id);

CREATE INDEX tasks_status_run_id_idx ON tasks (status, run_id);
CREATE INDEX tasks_parent_id_idx ON tasks (parent_id);

CREATE INDEX tasks_lease_idx ON tasks (lease_expires_at) WHERE status = 'running';

CREATE INDEX tasks_updated_idx ON tasks (updated_at) WHERE status = 'pending';

CREATE INDEX tasks_parent_spawn_idx ON tasks (parent_id, spawn_seq);

CREATE INDEX outbox_task_id_idx ON outbox (task_id);

CREATE INDEX tool_calls_run_created_idx ON tool_calls (run_id, created_at);
