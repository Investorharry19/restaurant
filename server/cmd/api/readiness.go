package main

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

const workerHeartbeatTimeout = 10 * time.Second

type readinessDatabase interface {
	PingContext(context.Context) error
}

type workerHeartbeat struct {
	lastSuccess atomic.Int64
}

func (heartbeat *workerHeartbeat) beat() {
	heartbeat.lastSuccess.Store(time.Now().UnixNano())
}

func (heartbeat *workerHeartbeat) ready(now time.Time) bool {
	lastSuccess := heartbeat.lastSuccess.Load()
	return lastSuccess != 0 && now.Sub(time.Unix(0, lastSuccess)) <= workerHeartbeatTimeout
}

type readinessProbe struct {
	db      readinessDatabase
	workers []*workerHeartbeat
}

func (probe readinessProbe) PingContext(ctx context.Context) error {
	if err := probe.db.PingContext(ctx); err != nil {
		return err
	}

	now := time.Now()
	for _, worker := range probe.workers {
		if !worker.ready(now) {
			return errors.New("background worker heartbeat expired")
		}
	}
	return nil
}
