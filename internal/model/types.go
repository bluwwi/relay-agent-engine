// Package model defines the vocabulary shared by every Relay process:
// statuses, journal kinds, wire records and sentinel errors.
//
// It deliberately imports nothing from the rest of the project. Every other
// package may import model, so keeping it dependency-free prevents an import
// cycle (Go rejects cycles at compile time).
package model

import "errors"

type Kind string

const (
	KindModelCall Kind = "model_call"
	KindToolCall  Kind = "tool_call"
	KindSpawn     Kind = "spawn"
)

// TaskStatus mirrors the task_status enum in 0001_init.up.sql.
// if failed -> pending (retry) -> dead (it is done intentionally)

type TaskStatus string

const (
	StatusPending   TaskStatus = "pending"
	StatusRunning   TaskStatus = "running"
	StatusBlocked   TaskStatus = "blocked"
	StatusCompleted TaskStatus = "completed"
	StatusDead      TaskStatus = "dead"
)

func (s TaskStatus) IsTerminal() bool {
	return s == StatusCompleted || s == StatusDead
}

type RunStatus string

const (
	RunActive    RunStatus = "active"
	RunCompleted RunStatus = "completed"
	RunFailed    RunStatus = "failed"
)

var (
	ErrSuspend = errors.New("suspend")

	ErrNonDeterministic = errors.New("non-determinism")

	ErrPermanent = errors.New("permanent")

	ErrFenced = errors.New("fenced")
)
