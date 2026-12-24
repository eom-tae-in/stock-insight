package calculate

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/work"
)

// Worker는 줄에 있는 쌍을 계산한다. 여러 대가 떠도 같은 쌍을 함께 집지 않는다.
type Worker struct {
	*work.Loop

	store  *store.Store
	source *source.Client
	now    func() time.Time
}

// NewWorker는 아직 돌지 않는 Worker를 만든다.
func NewWorker(data *store.Store, client *source.Client, now func() time.Time) *Worker {
	w := &Worker{store: data, source: client, now: now}
	w.Loop = work.NewLoop("relations", 4, 30*time.Second, w.Step)
	return w
}

// Step은 쌍 하나를 계산한다. 할 일이 없으면 false다.
func (w *Worker) Step(ctx context.Context) (bool, error) {
	job, err := w.store.NextRelation(ctx, w.now())
	if job == nil || err != nil {
		return false, err
	}
	result, err := Pair(ctx, w.source, job.Pair, w.now())
	if err != nil {
		if ctx.Err() != nil {
			return false, nil
		}
		if !errors.Is(err, errComing) {
			slog.Warn("relation was not calculated", "interest", job.Interest, "stock", job.Stock, "error", err)
		}
		return true, w.store.PostponeRelation(ctx, job, w.now().Add(work.Backoff(job.Attempts)))
	}
	return true, w.store.SaveRelation(ctx, job, *result)
}
