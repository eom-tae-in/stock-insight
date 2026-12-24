package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/jackc/pgx/v5"
)

// Task는 받아야 할 시계열 하나다.
type Task struct {
	ID        int
	SeriesKey string
	Pool      string
	Attempts  int
	Through   *time.Time // 가진 데이터의 마지막 날. 없으면 처음 받는다
	Searched  bool       // 가진 데이터에 0보다 큰 값이 있다
}

// Cadence는 며칠마다 갱신하는지다. 최근에 본 것일수록 자주 받는다.
// 네이버는 날마다, Google은 30일 안에 봤으면 매주, 60일 안이면 2주, 아니면 4주다(ADR-0008).
func Cadence(provider string, lastUsedOn, today time.Time) int {
	switch {
	case provider == interest.Naver:
		return 1
	case !lastUsedOn.Before(today.AddDate(0, 0, -30)):
		return 7
	case !lastUsedOn.Before(today.AddDate(0, 0, -60)):
		return 14
	default:
		return 28
	}
}

// HasWork는 처음 받을 것이나 구독이 있는 것이 있는지다.
func (s *Store) HasWork(ctx context.Context, provider string) (found bool, err error) {
	err = s.DB.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM series s WHERE s.provider = $1 AND (s.state IN ('QUEUED', 'COLLECTING', 'WAITING_QUOTA')
		        OR s.state = 'READY' AND EXISTS (SELECT 1 FROM subscriptions b WHERE b.series_key = s.series_key AND b.active)))`,
		provider).Scan(&found)
	return found, err
}

// NextTask는 pools 안에서 지금 받을 시계열을 하나 고른다. 없으면 nil이다. latest는 공급원이 낸 마지막 날이다.
// 사용자가 부탁한 것, 찾기의 후보, 갱신 순서다. 갱신은 구독이 많고 최근에 본 것부터 한다(ADR-0010).
func (s *Store) NextTask(ctx context.Context, provider string, pools []string, latest, now time.Time) (*Task, error) {
	today := interest.DateIn(now, interest.Seoul)
	var task Task
	err := s.DB.QueryRow(ctx, `
		SELECT id, series_key, todo.pool, attempts, data_through,
		       EXISTS (SELECT 1 FROM revisions r, unnest(r.values) AS value
		               WHERE r.series_id = id AND r.revision = todo.revision AND value > 0)
		FROM (
		    SELECT s.id, s.series_key, s.attempts, s.data_through, s.revision, s.next_attempt_at, s.last_used_on,
		           s.pool, 0 AS holders
		    FROM series s
		    WHERE s.provider = $1 AND s.state IN ('QUEUED', 'COLLECTING', 'WAITING_QUOTA')
		    UNION ALL
		    SELECT s.id, s.series_key, s.attempts, s.data_through, s.revision, s.next_attempt_at, s.last_used_on,
		           'REFRESH', count(*)
		    FROM series s JOIN subscriptions b ON b.series_key = s.series_key AND b.active
		    WHERE s.provider = $1 AND s.state = 'READY'
		      AND s.data_through + CASE WHEN s.provider = 'NAVER' THEN 1
		                                WHEN s.last_used_on >= $4::date - 30 THEN 7
		                                WHEN s.last_used_on >= $4::date - 60 THEN 14
		                                ELSE 28 END <= $3::date
		    GROUP BY s.id
		) todo
		WHERE next_attempt_at <= $5 AND todo.pool = ANY($2)
		ORDER BY array_position(ARRAY['USER', 'DISCOVERY', 'REFRESH'], todo.pool), holders DESC,
		         CASE WHEN todo.pool = 'REFRESH' THEN last_used_on END DESC, next_attempt_at, id
		LIMIT 1`, provider, pools, latest, today, now,
	).Scan(&task.ID, &task.SeriesKey, &task.Pool, &task.Attempts, &task.Through, &task.Searched)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &task, err
}

// MarkCollecting은 받기 시작했다고 적는다. 갱신은 화면에 있는 값을 그대로 쓰므로 바꾸지 않는다.
func (s *Store) MarkCollecting(ctx context.Context, task *Task) error {
	_, err := s.DB.Exec(ctx, "UPDATE series SET state = 'COLLECTING' WHERE id = $1 AND state <> 'READY'", task.ID)
	return err
}

// Requeue는 받지 못한 것을 줄에 그대로 돌려놓는다. 공급원이 거절한 것은 시계열의 실패로 세지 않는다.
func (s *Store) Requeue(ctx context.Context, task *Task) error {
	_, err := s.DB.Exec(ctx, "UPDATE series SET state = 'QUEUED' WHERE id = $1 AND state = 'COLLECTING'", task.ID)
	return err
}

// Fail은 실패를 적고 다시 시도할 때를 정한다. 처음 받는 것이 giveUp이면 FAILED로 멈춘다.
func (s *Store) Fail(ctx context.Context, task *Task, reason error, now, next time.Time, giveUp bool) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE series SET attempts = attempts + 1, last_error = $2, next_attempt_at = $3, last_failed_at = $5,
		    state = CASE WHEN state = 'READY' THEN 'READY' WHEN $4 THEN 'FAILED' ELSE 'QUEUED' END
		WHERE id = $1`, task.ID, reason.Error(), next, giveUp, now)
	return err
}

// ErrOlder는 받은 데이터가 가진 것보다 앞에서 끝나는 경우다.
var ErrOlder = errors.New("가진 데이터보다 오래된 것이 왔다")

// Save는 새 판을 넣고, 지금 판을 바꾸고, 알릴 이벤트를 한 번에 적는다. 바로 앞의 판만 남긴다.
func (s *Store) Save(ctx context.Context, task *Task, series *interest.Series, now, next time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		through := series.End()
		var revision int64
		err := tx.QueryRow(ctx, `
			UPDATE series SET state = 'READY', attempts = 0, last_error = NULL, next_attempt_at = $3,
			    revision = revision + 1, data_through = $2
			WHERE id = $1 AND (data_through IS NULL OR data_through <= $2) RETURNING revision`,
			task.ID, through, next).Scan(&revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %s", ErrOlder, through.Format(time.DateOnly))
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO revisions (series_id, revision, starts_on, step_days, "values", fetched_at)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			task.ID, revision, series.Start, series.Step, series.Values, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			"DELETE FROM revisions WHERE series_id = $1 AND revision < $2", task.ID, revision-1); err != nil {
			return err
		}
		data, err := json.Marshal(map[string]any{
			"series_key": task.SeriesKey, "revision": revision, "data_through": through.Format(time.DateOnly),
		})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO outbox (type, data) VALUES ('interest.updated', $1)", data)
		return err
	})
}

// IsRefresh는 이미 있는 시계열을 갱신하는 일인지다.
func (t *Task) IsRefresh() bool { return t.Pool == quota.Refresh }
