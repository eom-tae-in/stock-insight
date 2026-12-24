package calculate

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
)

const (
	workers     = 4
	idle        = 30 * time.Second
	cleanEvery  = time.Hour
	firstRetry  = 10 * time.Second
	longestWait = time.Hour
)

// Worker는 줄에 있는 쌍을 계산한다. 여러 대가 떠도 같은 쌍을 함께 집지 않는다.
type Worker struct {
	Store  *store.Store
	Source *source.Client
	Now    func() time.Time

	wake chan struct{}
}

// NewWorker는 아직 돌지 않는 Worker를 만든다.
func NewWorker(data *store.Store, client *source.Client, now func() time.Time) *Worker {
	return &Worker{data, client, now, make(chan struct{}, workers)}
}

// Wake는 쉬고 있는 일꾼을 깨운다.
func (w *Worker) Wake() {
	for range workers {
		select {
		case w.wake <- struct{}{}:
		default:
			return
		}
	}
}

// Run은 ctx가 끝날 때까지 계산한다.
func (w *Worker) Run(ctx context.Context) {
	var group sync.WaitGroup
	for range workers {
		group.Go(func() {
			for ctx.Err() == nil {
				if worked, err := w.Step(ctx); err != nil && ctx.Err() == nil {
					slog.Error("relations are not reachable", "error", err)
				} else if worked {
					continue
				}
				w.rest(ctx)
			}
		})
	}
	group.Go(func() {
		for ctx.Err() == nil {
			if err := w.Store.Clean(ctx, w.Now()); err != nil && ctx.Err() == nil {
				slog.Error("old relations were not removed", "error", err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(cleanEvery):
			}
		}
	})
	group.Wait()
}

func (w *Worker) rest(ctx context.Context) {
	timer := time.NewTimer(idle)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-w.wake:
	case <-timer.C:
	}
}

// Step은 쌍 하나를 계산한다. 할 일이 없으면 false다.
func (w *Worker) Step(ctx context.Context) (bool, error) {
	job, err := w.Store.NextRelation(ctx, w.Now())
	if job == nil || err != nil {
		return false, err
	}
	result, err := Pair(ctx, w.Source, job.Pair, w.Now())
	if err != nil {
		if ctx.Err() != nil {
			return false, nil
		}
		if !errors.Is(err, errComing) {
			slog.Warn("relation was not calculated", "interest", job.Interest, "stock", job.Stock, "error", err)
		}
		return true, w.Store.PostponeRelation(ctx, job, w.Now().Add(Backoff(job.Attempts)))
	}
	return true, w.Store.SaveRelation(ctx, job, *result)
}

// Backoff는 이어서 실패할수록 두 배씩 길게 쉰다.
func Backoff(attempts int) time.Duration {
	return min(longestWait, firstRetry<<min(attempts, 10))
}
