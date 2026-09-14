package model

import "time"

type Worker struct {
	ID            string    `json:"id"`
	Tiers         []string  `json:"tiers"`
	InFlight      int       `json:"in_flight"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	Alive         bool      `json:"alive"`
}
