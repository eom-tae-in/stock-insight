package store

import (
	"context"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/jackc/pgx/v5"
)

// Total은 공급원 하나에서 받는 시계열의 수다.
type Total struct {
	Through *time.Time
	Count   int
	Failed  int        // 마지막으로 받을 때 실패한 것
	Overdue *time.Time // 구독이 있는 것 가운데 가장 먼저 새로 받았어야 할 날
}

// Totals는 공급원의 수를 준다. 갱신하는 간격은 NextTask와 같다.
func (s *Store) Totals(ctx context.Context, provider string, now time.Time) (total Total, err error) {
	err = s.DB.QueryRow(ctx, `
		SELECT max(s.data_through), count(*) FILTER (WHERE s.state <> 'NOT_COLLECTED'), count(*) FILTER (WHERE s.attempts > 0),
		       min(s.data_through + CASE WHEN s.provider = 'NAVER' THEN 1
		                                 WHEN s.last_used_on >= $2::date - 30 THEN 7
		                                 WHEN s.last_used_on >= $2::date - 60 THEN 14
		                                 ELSE 28 END)
		           FILTER (WHERE s.state = 'READY' AND EXISTS (
		               SELECT 1 FROM subscriptions b WHERE b.series_key = s.series_key AND b.active))
		FROM series s WHERE s.provider = $1`, provider, interest.DateIn(now, interest.Seoul),
	).Scan(&total.Through, &total.Count, &total.Failed, &total.Overdue)
	return total, err
}

// Budget은 이번 기간에 쓴 요청과 한도다.
type Budget struct {
	Used, Limit int
	EndsOn      *time.Time // SerpApi에 아직 묻지 않았으면 nil
}

// Budget은 한도의 모든 몫을 더해 준다. 남겨 두는 양도 한도에 넣는다.
func (s *Store) Budget(ctx context.Context, provider string, now time.Time) (result Budget, err error) {
	plan := s.Plans[provider]
	result.Limit = plan.Reserve
	for _, share := range plan.Shares {
		result.Limit += share.Limit
	}
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		b, err := readBudget(ctx, tx, provider, now)
		if err != nil || b == nil {
			return err
		}
		for _, used := range b.used {
			result.Used += used
		}
		result.EndsOn = &b.period.EndsOn
		return nil
	})
	return result, err
}

// Failure는 마지막으로 받을 때 실패한 시계열이다.
type Failure struct {
	SeriesKey     string
	Reason        string
	Attempts      int
	Stopped       bool // 스스로 다시 시도하지 않는다
	LastFailedAt  *time.Time
	NextAttemptAt time.Time
}

// Failures는 멈춘 것부터, 최근에 실패한 순서로 준다.
func (s *Store) Failures(ctx context.Context, limit int) ([]Failure, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT series_key, coalesce(last_error, ''), attempts, state = 'FAILED', last_failed_at, next_attempt_at
		FROM series WHERE attempts > 0
		ORDER BY state = 'FAILED' DESC, last_failed_at DESC NULLS LAST, id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Failure])
}

// Retry는 실패한 것을 바로 다시 받게 한다. keys가 비어 있으면 그 공급원의 모두다. 한도는 받을 때 확인한다.
func (s *Store) Retry(ctx context.Context, provider string, keys []string, now time.Time) (int, error) {
	tag, err := s.DB.Exec(ctx, `
		UPDATE series
		SET state = CASE WHEN state = 'FAILED' THEN 'QUEUED' ELSE state END, attempts = 0, next_attempt_at = $3
		WHERE provider = $1 AND attempts > 0 AND (cardinality($2::text[]) = 0 OR series_key = ANY($2))`,
		provider, append([]string{}, keys...), now)
	return int(tag.RowsAffected()), err
}
