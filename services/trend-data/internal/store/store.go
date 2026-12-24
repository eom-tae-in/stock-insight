// Package store는 trend-data의 PostgreSQL을 읽고 쓴다.
package store

import (
	"context"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store는 DB 연결과 공급원마다의 한도를 가진다.
type Store struct {
	DB    *pgxpool.Pool
	Plans map[string]quota.Plan
}

// inTx는 fn이 성공했을 때만 저장한다.
func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, fn)
}

// Request는 시계열을 수집할 줄에 넣는다. 이미 있거나 수집 중이면 created가 false다.
func (s *Store) Request(ctx context.Context, key interest.Key, pool string, now time.Time) (state string, created bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		state, created, err = request(ctx, tx, key, pool, now)
		if err != nil || !created {
			return err
		}
		allowed, err := s.allowed(ctx, tx, key.Provider, now)
		if err != nil {
			return err
		}
		if err := settle(ctx, tx, key.Provider, allowed); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT state FROM series WHERE series_key = $1", key.String()).Scan(&state)
	})
	return state, created, err
}

// request는 받은 적이 없거나, 지웠거나, 실패한 것만 줄에 넣는다. 데이터가 없던 검색어는 next_attempt_at까지 다시 묻지 않는다.
func request(ctx context.Context, tx pgx.Tx, key interest.Key, pool string, now time.Time) (state string, created bool, err error) {
	err = tx.QueryRow(ctx, `
		INSERT INTO series AS s (series_key, provider, state, pool, next_attempt_at, last_used_on)
		VALUES ($1, $2, 'QUEUED', $3, $4, $5)
		ON CONFLICT (series_key) DO UPDATE
		SET last_used_on = greatest(s.last_used_on, excluded.last_used_on),
		    -- 찾기의 후보로 기다리던 것을 사용자가 부탁하면 앞당긴다
		    pool = CASE WHEN excluded.pool = 'USER' OR s.state IN ('NOT_COLLECTED', 'FAILED') THEN excluded.pool ELSE s.pool END,
		    state = CASE WHEN s.state = 'NOT_COLLECTED' OR s.state = 'FAILED' AND s.next_attempt_at <= $4 THEN 'QUEUED' ELSE s.state END,
		    attempts = CASE WHEN s.state = 'FAILED' AND s.next_attempt_at <= $4 THEN 0 ELSE s.attempts END,
		    next_attempt_at = CASE WHEN s.state = 'NOT_COLLECTED' THEN $4 ELSE s.next_attempt_at END
		RETURNING new.state, old.state IS NULL OR old.state <> new.state`,
		key.String(), key.Provider, pool, now, interest.DateIn(now, interest.Seoul)).Scan(&state, &created)
	return state, created, err
}

// Record는 시계열 하나의 상태와 지금 판이다. 받은 적이 없으면 Series가 nil이다.
type Record struct {
	State      string
	LastUsedOn time.Time
	Subscribed bool
	Revision   int64
	FetchedAt  time.Time
	Series     *interest.Series
}

// Read는 있는 것만 준다.
func (s *Store) Read(ctx context.Context, keys []string) (map[string]Record, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT s.series_key, s.state, s.last_used_on,
		       EXISTS (SELECT 1 FROM subscriptions b WHERE b.series_key = s.series_key AND b.active),
		       r.revision, r.fetched_at, r.starts_on, r.step_days, r.values
		FROM series s LEFT JOIN revisions r ON r.series_id = s.id AND r.revision = s.revision
		WHERE s.series_key = ANY($1)`, keys)
	if err != nil {
		return nil, err
	}
	records := map[string]Record{}
	for rows.Next() {
		var key string
		var record Record
		var revision *int64
		var fetchedAt, start *time.Time
		var step *int
		var values []*float64
		if err := rows.Scan(&key, &record.State, &record.LastUsedOn, &record.Subscribed,
			&revision, &fetchedAt, &start, &step, &values); err != nil {
			rows.Close()
			return nil, err
		}
		if revision != nil {
			record.Revision, record.FetchedAt = *revision, *fetchedAt
			record.Series = &interest.Series{Start: *start, Step: *step, Values: values}
		}
		records[key] = record
	}
	return records, rows.Err()
}

// States는 있는 것의 상태만 준다.
func (s *Store) States(ctx context.Context, keys []string) (map[string]string, error) {
	rows, err := s.DB.Query(ctx, "SELECT series_key, state FROM series WHERE series_key = ANY($1)", keys)
	if err != nil {
		return nil, err
	}
	states := map[string]string{}
	var key, state string
	_, err = pgx.ForEachRow(rows, []any{&key, &state}, func() error {
		states[key] = state
		return nil
	})
	return states, err
}
