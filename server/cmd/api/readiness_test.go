package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeReadinessDatabase struct {
	err error
}

func (database fakeReadinessDatabase) PingContext(context.Context) error {
	return database.err
}

func TestReadinessProbeRequiresRecentWorkerHeartbeats(t *testing.T) {
	heartbeat := &workerHeartbeat{}
	probe := readinessProbe{
		db:      fakeReadinessDatabase{},
		workers: []*workerHeartbeat{heartbeat},
	}

	if err := probe.PingContext(context.Background()); err == nil {
		t.Fatal("expected readiness to fail before the worker heartbeat")
	}

	heartbeat.beat()
	if err := probe.PingContext(context.Background()); err != nil {
		t.Fatalf("readiness failed after a recent heartbeat: %v", err)
	}

	heartbeat.lastSuccess.Store(time.Now().Add(-workerHeartbeatTimeout - time.Second).UnixNano())
	if err := probe.PingContext(context.Background()); err == nil {
		t.Fatal("expected readiness to fail after the worker heartbeat expired")
	}
}

func TestReadinessProbeReportsDatabaseErrors(t *testing.T) {
	databaseErr := errors.New("database unavailable")
	probe := readinessProbe{db: fakeReadinessDatabase{err: databaseErr}}

	if err := probe.PingContext(context.Background()); !errors.Is(err, databaseErr) {
		t.Fatalf("readiness error = %v, want database error", err)
	}
}
