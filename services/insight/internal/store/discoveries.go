package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// 찾는 대상, 상태, 단계. 값은 contracts/insight/api/openapi.yaml과 같다.
const (
	Keyword = "KEYWORD"
	KRStock = "KR_STOCK"
	USStock = "US_STOCK"

	Running      = "RUNNING"
	WaitingQuota = "WAITING_QUOTA"
	Succeeded    = "SUCCEEDED"
	Failed       = "FAILED"

	Selecting   = "SELECTING"
	Collecting  = "COLLECTING"
	Calculating = "CALCULATING"
	Done        = "DONE"
)

// Discovery는 찾기 하나의 진행 상황이다.
type Discovery struct {
	ID, Base, Target string
	State, Stage     string
	Done, Total      int
	Candidates       int
	Passed           *int // 끝나기 전에는 nil
}

const discoveryColumns = `id::text, base_series_key, target, state, stage, done, total, candidate_count, passed_count`

func (d *Discovery) fields() []any {
	return []any{&d.ID, &d.Base, &d.Target, &d.State, &d.Stage, &d.Done, &d.Total, &d.Candidates, &d.Passed}
}

func one(row pgx.Row, fields []any) (found bool, err error) {
	err = row.Scan(fields...)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// FindDiscovery는 진행 중이거나 30일 안에 끝난 찾기다. 없으면 nil이다. 실패한 것은 없는 것으로 본다.
func (s *Store) FindDiscovery(ctx context.Context, base, target string, now time.Time) (*Discovery, error) {
	var d Discovery
	found, err := one(s.DB.QueryRow(ctx, `
		SELECT `+discoveryColumns+` FROM discoveries
		WHERE base_series_key = $1 AND target = $2 AND state <> 'FAILED' AND (finished_at IS NULL OR finished_at >= $3)`,
		base, target, now.Add(-keepDiscovery)), d.fields())
	if !found {
		return nil, err
	}
	return &d, nil
}

// ReadDiscovery는 번호로 찾는다. 없으면 nil이다.
func (s *Store) ReadDiscovery(ctx context.Context, id string) (*Discovery, error) {
	var d Discovery
	found, err := one(s.DB.QueryRow(ctx, "SELECT "+discoveryColumns+" FROM discoveries WHERE id = $1", id), d.fields())
	if !found {
		return nil, err
	}
	return &d, nil
}

// StartDiscovery는 찾기를 시작한다. 동시에 시작하면 하나만 만들고 나머지는 그것을 받는다.
func (s *Store) StartDiscovery(
	ctx context.Context, base, target string, now time.Time,
) (id string, created bool, err error) {
	stage := Selecting
	if target == KRStock {
		stage = Calculating
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			DELETE FROM discoveries WHERE base_series_key = $1 AND target = $2 AND finished_at < $3`,
			base, target, now.Add(-keepDiscovery)); err != nil {
			return err
		}
		created, err = one(tx.QueryRow(ctx, `
			INSERT INTO discoveries (base_series_key, target, stage, stage_since, next_attempt_at)
			VALUES ($1, $2, $3, $4, $4) ON CONFLICT DO NOTHING RETURNING id::text`, base, target, stage, now), []any{&id})
		if created || err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			SELECT id::text FROM discoveries WHERE base_series_key = $1 AND target = $2 AND state <> 'FAILED'`,
			base, target).Scan(&id)
	})
	return id, created, err
}

// DiscoveryJob은 일꾼이 집은 찾기다. 고친 뒤 SaveDiscovery로 적는다.
type DiscoveryJob struct {
	Discovery
	StageSince time.Time
	Requested  bool
	FinishedAt *time.Time
	Wanted     int64
	Calculated int64
	Attempts   int

	lease time.Time
}

// NextDiscovery는 할 일이 있는 찾기를 하나 집는다. 없으면 nil이다. 진행 중인 것이 다시 계산할 것보다 먼저다.
func (s *Store) NextDiscovery(ctx context.Context, now time.Time) (*DiscoveryJob, error) {
	var job DiscoveryJob
	found, err := one(s.DB.QueryRow(ctx, `
		UPDATE discoveries SET next_attempt_at = $2
		WHERE id = (
		    SELECT id FROM discoveries
		    WHERE (state IN ('RUNNING', 'WAITING_QUOTA') OR state = 'SUCCEEDED' AND wanted > calculated)
		      AND next_attempt_at <= $1
		    ORDER BY state = 'SUCCEEDED', next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+discoveryColumns+`, stage_since, requested, finished_at, wanted, calculated, attempts, next_attempt_at`,
		now, now.Add(lease)), append(job.fields(), &job.StageSince, &job.Requested, &job.FinishedAt, &job.Wanted,
		&job.Calculated, &job.Attempts, &job.lease))
	if !found {
		return nil, err
	}
	return &job, nil
}

// Candidate는 찾기의 후보다. Stock은 종목일 때만, Relation은 계산한 뒤에만 있다.
type Candidate struct {
	SeriesKey, Name string
	Stock           *StockFacts
	Relation        *Relation
	Chance          float64 // 후보 수까지 반영한 우연일 확률
}

// StockFacts는 결과를 거르는 데 쓰는 종목의 정보다.
type StockFacts struct {
	Ticker, Market, ProductType    string
	Leveraged                      bool
	MarketCap, AverageTradingValue *float64
}

// SaveDiscovery는 고친 job을 적고 next에 이어서 하게 한다. candidates가 nil이 아니면 후보를 통째로 바꾼다.
// 그사이 다른 일꾼이 집었거나 새 이벤트가 왔으면 아무것도 적지 않는다. 그쪽이 다시 한다.
func (s *Store) SaveDiscovery(ctx context.Context, job *DiscoveryJob, next time.Time, candidates []Candidate) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE discoveries SET state = $3, stage = $4, done = $5, total = $6, candidate_count = $7, passed_count = $8,
			    stage_since = $9, requested = $10, finished_at = $11, calculated = $12, attempts = $13, next_attempt_at = $14
			WHERE id = $1 AND next_attempt_at = $2`,
			job.ID, job.lease, job.State, job.Stage, job.Done, job.Total, job.Candidates, job.Passed,
			job.StageSince, job.Requested, job.FinishedAt, job.Calculated, job.Attempts, next)
		if err != nil || tag.RowsAffected() == 0 || candidates == nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM candidates WHERE discovery_id = $1", job.ID); err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, c := range candidates {
			stock, r := c.Stock, c.Relation
			if stock == nil {
				batch.Queue("INSERT INTO candidates (discovery_id, series_key, name) VALUES ($1, $2, $3)",
					job.ID, c.SeriesKey, c.Name)
			} else {
				batch.Queue(`
					INSERT INTO candidates (discovery_id, series_key, name, ticker, market, product_type, leveraged,
					    market_cap, average_trading_value) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
					job.ID, c.SeriesKey, c.Name, stock.Ticker, stock.Market, stock.ProductType, stock.Leveraged,
					stock.MarketCap, stock.AverageTradingValue)
			}
			if r != nil {
				batch.Queue(`
					UPDATE candidates SET verdict = $3, direction = $4, lag_weeks = $5, correlation = $6, chance = $7,
					    period_from = $8, period_to = $9, calculated_at = $10
					WHERE discovery_id = $1 AND series_key = $2`,
					job.ID, c.SeriesKey, r.Verdict, r.Direction, r.LagWeeks, r.Correlation, c.Chance, r.From, r.To, r.CalculatedAt)
			}
		}
		return tx.SendBatch(ctx, batch).Close()
	})
}

// Candidates는 찾기의 후보를 준다. 종목의 정보와 계산한 결과는 없다.
func (s *Store) Candidates(ctx context.Context, id string) ([]Candidate, error) {
	rows, err := s.DB.Query(ctx,
		"SELECT series_key, name FROM candidates WHERE discovery_id = $1 ORDER BY series_key", id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (c Candidate, err error) {
		return c, row.Scan(&c.SeriesKey, &c.Name)
	})
}

// Filter는 종목 찾기의 결과를 거르는 조건이다. 비어 있는 목록은 거르지 않는다.
type Filter struct {
	Markets, ProductTypes   []string
	MinTradingValue, MinCap float64
	Leveraged               bool
}

// Results는 통과한 후보를 관계가 높은 순서로 준다. filter가 nil이면 거르지 않는다. total은 거른 뒤의 개수다.
func (s *Store) Results(
	ctx context.Context, id string, filter *Filter, offset, limit int,
) (items []Candidate, total int, err error) {
	where, args := "discovery_id = $1 AND verdict IN ('CLEAR', 'MODERATE')", []any{id}
	if filter != nil {
		where += ` AND (cardinality($2::text[]) = 0 OR market = ANY($2)) AND (cardinality($3::text[]) = 0 OR product_type = ANY($3))
			AND coalesce(average_trading_value, 0) >= $4 AND coalesce(market_cap, 0) >= $5 AND ($6 OR NOT leveraged)`
		args = append(args, append([]string{}, filter.Markets...), append([]string{}, filter.ProductTypes...),
			filter.MinTradingValue, filter.MinCap, filter.Leveraged)
	}
	err = pgx.BeginTxFunc(ctx, s.DB, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM candidates WHERE "+where, args...).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT series_key, name, ticker, market, product_type, leveraged, market_cap, average_trading_value,
			       verdict, direction, lag_weeks, correlation, chance, period_from, period_to, calculated_at
			FROM candidates WHERE `+where+`
			ORDER BY verdict <> 'CLEAR', abs(correlation) DESC, chance, series_key
			OFFSET `+strconv.Itoa(offset)+` LIMIT `+strconv.Itoa(limit), args...)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (c Candidate, err error) {
			var ticker, market, product *string
			var leveraged *bool
			var facts StockFacts
			c.Relation = &Relation{}
			r := c.Relation
			if err := row.Scan(&c.SeriesKey, &c.Name, &ticker, &market, &product, &leveraged, &facts.MarketCap,
				&facts.AverageTradingValue, &r.Verdict, &r.Direction, &r.LagWeeks, &r.Correlation, &c.Chance, &r.From, &r.To,
				&r.CalculatedAt); err != nil {
				return c, err
			}
			if ticker != nil {
				facts.Ticker, facts.Market, facts.ProductType, facts.Leveraged = *ticker, *market, *product, *leveraged
				c.Stock = &facts
			}
			return c, nil
		})
		return err
	})
	return items, total, err
}

// changeDiscoveries는 바뀐 관심도가 든 찾기를 다시 계산하게 한다. 아직 끝나지 않은 것은 끝난 뒤에 본다.
func changeDiscoveries(ctx context.Context, tx pgx.Tx, keys []string, now time.Time) error {
	_, err := tx.Exec(ctx, `
		UPDATE discoveries d SET wanted = wanted + 1,
		    attempts = CASE WHEN state = 'SUCCEEDED' THEN 0 ELSE attempts END,
		    next_attempt_at = CASE WHEN state <> 'SUCCEEDED' THEN next_attempt_at
		                           WHEN wanted > calculated THEN least(next_attempt_at, $2::timestamptz + $3::interval)
		                           ELSE $2::timestamptz + $3::interval END
		FROM (SELECT id FROM discoveries
		      WHERE state <> 'FAILED' AND (base_series_key = ANY($1)
		          OR id IN (SELECT discovery_id FROM candidates WHERE series_key = ANY($1) AND ticker IS NULL))
		      ORDER BY id FOR UPDATE) p
		WHERE d.id = p.id`, keys, now, settle)
	return err
}

// Selection은 30일 안에 Claude가 고른 후보다. 없으면 found가 false다.
func (s *Store) Selection(ctx context.Context, target, subject string, now time.Time) (names []string, found bool, err error) {
	found, err = one(s.DB.QueryRow(ctx,
		"SELECT names FROM selections WHERE target = $1 AND subject = $2 AND selected_at >= $3",
		target, subject, now.Add(-keepDiscovery)), []any{&names})
	return names, found, err
}

// SaveSelection은 Claude가 고른 후보를 적는다.
func (s *Store) SaveSelection(ctx context.Context, target, subject string, names []string, now time.Time) error {
	_, err := s.DB.Exec(ctx, `
		INSERT INTO selections (target, subject, names, selected_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (target, subject) DO UPDATE SET names = excluded.names, selected_at = excluded.selected_at`,
		target, subject, append([]string{}, names...), now)
	return err
}

// Spend는 이번 달에 cost(나노달러)를 더 써도 budget을 넘지 않으면 적고 true를 준다.
func (s *Store) Spend(ctx context.Context, month time.Time, cost, budget int64) (bool, error) {
	if cost > budget {
		return false, nil
	}
	tag, err := s.DB.Exec(ctx, `
		INSERT INTO llm_spending AS l (month, nano_dollars) VALUES ($1, $2)
		ON CONFLICT (month) DO UPDATE SET nano_dollars = l.nano_dollars + excluded.nano_dollars
		WHERE l.nano_dollars + excluded.nano_dollars <= $3`, month, cost, budget)
	return tag.RowsAffected() > 0, err
}

// Spent는 그 달에 쓴 돈(나노달러)이다.
func (s *Store) Spent(ctx context.Context, month time.Time) (used int64, err error) {
	err = s.DB.QueryRow(ctx, "SELECT coalesce(max(nano_dollars), 0) FROM llm_spending WHERE month = $1", month).Scan(&used)
	return used, err
}

// GiveBack은 미리 적은 것 가운데 쓰지 않은 돈을 돌려놓는다.
func (s *Store) GiveBack(ctx context.Context, month time.Time, unused int64) error {
	_, err := s.DB.Exec(ctx, "UPDATE llm_spending SET nano_dollars = nano_dollars - $2 WHERE month = $1", month, unused)
	return err
}
