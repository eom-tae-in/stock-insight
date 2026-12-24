// Package work는 DB의 줄에서 일을 집어 처리하는 일꾼을 돌린다.
package work

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Loop는 할 일이 있는 동안 이어서 하고, 없으면 쉬다가 깨우거나 idle이 지나면 다시 본다.
type Loop struct {
	name    string
	workers int
	idle    time.Duration
	step    func(context.Context) (worked bool, err error)
	wake    chan struct{}
}

// NewLoop는 아직 돌지 않는 Loop를 만든다. step은 일 하나를 하고, 할 일이 없으면 false를 준다.
func NewLoop(name string, workers int, idle time.Duration, step func(context.Context) (bool, error)) *Loop {
	return &Loop{name, workers, idle, step, make(chan struct{}, workers)}
}

// Wake는 쉬고 있는 일꾼을 깨운다.
func (l *Loop) Wake() {
	for range l.workers {
		select {
		case l.wake <- struct{}{}:
		default:
			return
		}
	}
}

// Run은 ctx가 끝날 때까지 일한다.
func (l *Loop) Run(ctx context.Context) {
	var group sync.WaitGroup
	for range l.workers {
		group.Go(func() {
			for ctx.Err() == nil {
				if worked, err := l.step(ctx); err != nil && ctx.Err() == nil {
					slog.Error("work is not reachable", "work", l.name, "error", err)
				} else if worked {
					continue
				}
				l.rest(ctx)
			}
		})
	}
	group.Wait()
}

func (l *Loop) rest(ctx context.Context) {
	timer := time.NewTimer(l.idle)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-l.wake:
	case <-timer.C:
	}
}

const (
	firstRetry  = 10 * time.Second
	longestWait = time.Hour
)

// Backoff는 이어서 실패할수록 두 배씩 길게 쉰다.
func Backoff(attempts int) time.Duration {
	return min(longestWait, firstRetry<<min(attempts, 10))
}
