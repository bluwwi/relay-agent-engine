package store

import (
	"context"

	"relay-agent-engine/internal/model"
)

func (s *Store) UpsertWorker(ctx context.Context, id string, tiers []string, inFlight int) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO workers (id, tiers, in_flight, last_heartbeat)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (id) DO UPDATE
		SET tiers = EXCLUDED.tiers,
		    in_flight = EXCLUDED.in_flight,
		    last_heartbeat = now()`, id, tiers, inFlight)
	return err
}

func (s *Store) Workers(ctx context.Context) ([]model.Worker, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, tiers, in_flight, last_heartbeat
		FROM workers
		ORDER BY id`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var workers []model.Worker
	for rows.Next() {
		var w model.Worker
		if err := rows.Scan(&w.ID, &w.Tiers, &w.InFlight, &w.LastHeartbeat); err != nil {
			return nil, err
		}
		workers = append(workers, w)
	}
	return workers, rows.Err()
}
