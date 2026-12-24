// Package store는 insight의 PostgreSQL을 읽고 쓴다.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	keepReceived = 30 * 24 * time.Hour // ADR-0005
	keepUnused   = 90                  // 일. 시계열을 지우는 때와 같다(ADR-0006)

	keepDiscovery = 30 * 24 * time.Hour // 끝난 찾기와 Claude가 고른 후보(ADR-0014)

	// lease 안에 끝나지 않은 계산은 다른 쪽이 다시 집는다.
	lease = 5 * time.Minute
	// settle은 이벤트가 온 뒤 기다리는 시간이다. 주가, 지수, 분할 이벤트가 잇따라 와도 한 번만 계산한다.
	settle = 20 * time.Second
)

// Seoul은 "오늘"의 기준이다. 이미지에 시간대 파일이 없어 main이 time/tzdata를 넣는다.
var Seoul = mustLoad("Asia/Seoul")

func mustLoad(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

// Today는 한국의 오늘이다. 날짜는 UTC 자정으로 다룬다.
func Today(now time.Time) time.Time {
	year, month, day := now.In(Seoul).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Store는 DB 연결을 가진다.
type Store struct{ DB *pgxpool.Pool }

// Pair는 관심도와 종목 한 쌍이다.
type Pair struct{ Interest, Stock string }

// Relation은 한 쌍의 판정이다.
type Relation struct {
	Benchmark    *string
	Verdict      string
	Direction    *string
	LagWeeks     *int
	Correlation  *float64
	From, To     time.Time
	CalculatedAt time.Time
}

// Lookup은 pairs의 판정을 준다. 아직 계산하지 않은 쌍은 빠진다. 처음 보는 쌍은 계산할 줄에 넣는다.
func (s *Store) Lookup(ctx context.Context, pairs []Pair, now time.Time) (map[Pair]Relation, error) {
	interests, stocks := split(pairs)
	// 순서를 맞춰 잠가야 같은 쌍을 동시에 물어도 서로 기다리지 않는다.
	if _, err := s.DB.Exec(ctx, `
		INSERT INTO relations AS r (interest_series_key, stock_series_key, last_used_on, next_attempt_at)
		SELECT DISTINCT a, b, $3::date, $4::timestamptz FROM unnest($1::text[], $2::text[]) AS p (a, b) ORDER BY a, b
		ON CONFLICT (interest_series_key, stock_series_key) DO UPDATE SET last_used_on = excluded.last_used_on
		WHERE r.last_used_on < excluded.last_used_on`, interests, stocks, Today(now), now); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `
		SELECT r.interest_series_key, r.stock_series_key, r.verdict, r.direction, r.lag_weeks, r.correlation,
		       r.period_from, r.period_to, r.calculated_at
		FROM relations r JOIN unnest($1::text[], $2::text[]) AS p (a, b)
		  ON r.interest_series_key = p.a AND r.stock_series_key = p.b
		WHERE r.verdict IS NOT NULL`, interests, stocks)
	if err != nil {
		return nil, err
	}
	result := map[Pair]Relation{}
	var pair Pair
	var relation Relation
	_, err = pgx.ForEachRow(rows, []any{
		&pair.Interest, &pair.Stock, &relation.Verdict, &relation.Direction, &relation.LagWeeks, &relation.Correlation,
		&relation.From, &relation.To, &relation.CalculatedAt,
	}, func() error {
		result[pair] = relation
		return nil
	})
	return result, err
}

func split(pairs []Pair) (interests, stocks []string) {
	for _, pair := range pairs {
		interests, stocks = append(interests, pair.Interest), append(stocks, pair.Stock)
	}
	return interests, stocks
}

// Job은 계산할 한 쌍이다.
type Job struct {
	Pair
	Wanted   int64
	Attempts int
}

// NextRelation은 계산할 쌍을 하나 집는다. 없으면 nil이다. 한 번도 계산하지 않은 것이 먼저다.
func (s *Store) NextRelation(ctx context.Context, now time.Time) (*Job, error) {
	var job Job
	err := s.DB.QueryRow(ctx, `
		UPDATE relations SET next_attempt_at = $2
		WHERE (interest_series_key, stock_series_key) = (
		    SELECT interest_series_key, stock_series_key FROM relations
		    WHERE wanted > calculated AND next_attempt_at <= $1
		    ORDER BY verdict IS NOT NULL, next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING interest_series_key, stock_series_key, wanted, attempts`,
		now, now.Add(lease)).Scan(&job.Interest, &job.Stock, &job.Wanted, &job.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &job, err
}

// SaveRelation은 결과를 적는다. 계산하는 사이에 데이터가 또 바뀌었으면 줄에 남아 바로 다시 계산한다.
func (s *Store) SaveRelation(ctx context.Context, job *Job, r Relation) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE relations SET calculated = $3, attempts = 0, next_attempt_at = $4, benchmark_key = $5, verdict = $6,
		    direction = $7, lag_weeks = $8, correlation = $9, period_from = $10, period_to = $11, calculated_at = $4
		WHERE interest_series_key = $1 AND stock_series_key = $2 AND calculated < $3`,
		job.Interest, job.Stock, job.Wanted, r.CalculatedAt, r.Benchmark, r.Verdict, r.Direction, r.LagWeeks,
		r.Correlation, r.From, r.To)
	return err
}

// PostponeRelation은 계산하지 못한 쌍을 next에 다시 하게 한다. 전의 결과는 그대로 둔다.
// 그사이 데이터가 바뀌었으면 이벤트가 정한 때를 미루지 않는다.
func (s *Store) PostponeRelation(ctx context.Context, job *Job, next time.Time) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE relations SET attempts = attempts + 1, next_attempt_at = $3
		WHERE interest_series_key = $1 AND stock_series_key = $2 AND wanted = $4`, job.Interest, job.Stock, next, job.Wanted)
	return err
}

// Change는 이벤트가 알려 준 바뀐 시계열이다. All이 있으면 그 시장 전부다.
type Change struct {
	Keys []string
	All  string // KR, US, INDEX
	// Interest면 Keys가 관심도다. 끝난 찾기도 다시 계산한다.
	Interest bool
}

// ReceiveChange는 바뀐 시계열이 들어간 쌍을 다시 계산하게 한다. 이미 받은 이벤트는 무시한다.
// 계산할 때 늘 지금 데이터를 받으므로, 이벤트가 늦거나 순서가 바뀌어도 결과가 옛것으로 돌아가지 않는다.
func (s *Store) ReceiveChange(ctx context.Context, eventID string, change Change, now time.Time) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			"INSERT INTO inbox (event_id, received_at) VALUES ($1, $2) ON CONFLICT DO NOTHING", eventID, now)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		condition, value := "interest_series_key = ANY($2) OR stock_series_key = ANY($2) OR benchmark_key = ANY($2)", any(change.Keys)
		if change.All != "" {
			condition, value = "stock_series_key LIKE $2 OR benchmark_key LIKE $2", change.All+"|%"
		}
		// 여러 이벤트가 같은 쌍을 다른 순서로 잠그지 않게 한다.
		_, err = tx.Exec(ctx, `
			UPDATE relations r SET wanted = wanted + 1, attempts = 0,
			    next_attempt_at = CASE WHEN verdict IS NULL THEN $1::timestamptz
			                           WHEN wanted > calculated THEN least(next_attempt_at, $1::timestamptz + $3::interval)
			                           ELSE $1::timestamptz + $3::interval END
			FROM (SELECT interest_series_key AS a, stock_series_key AS b FROM relations
			      WHERE `+condition+` ORDER BY 1, 2 FOR UPDATE) p
			WHERE r.interest_series_key = p.a AND r.stock_series_key = p.b`, now, value, settle)
		if err != nil || !change.Interest {
			return err
		}
		return changeDiscoveries(ctx, tx, change.Keys, now)
	})
}

// Clean은 오래 쓰지 않은 쌍, 오래된 찾기와 후보 목록, 이벤트 기록을 지운다.
func (s *Store) Clean(ctx context.Context, now time.Time) error {
	_, received := s.DB.Exec(ctx, "DELETE FROM inbox WHERE received_at < $1", now.Add(-keepReceived))
	_, unused := s.DB.Exec(ctx, "DELETE FROM relations WHERE last_used_on < $1", Today(now).AddDate(0, 0, -keepUnused))
	_, finished := s.DB.Exec(ctx, "DELETE FROM discoveries WHERE finished_at < $1", now.Add(-keepDiscovery))
	_, selected := s.DB.Exec(ctx, "DELETE FROM selections WHERE selected_at < $1", now.Add(-keepDiscovery))
	return errors.Join(received, unused, finished, selected)
}
