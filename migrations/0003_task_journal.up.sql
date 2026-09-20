ALTER TABLE tasks ADD COLUMN replay_base integer NOT NULL DEFAULT 0;
CREATE TABLE task_steps (
 task_id uuid NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
 round integer NOT NULL, seq integer NOT NULL, kind text NOT NULL,
 request_hash text NOT NULL, request jsonb NOT NULL, result jsonb,
 PRIMARY KEY(task_id,round,seq)
);
