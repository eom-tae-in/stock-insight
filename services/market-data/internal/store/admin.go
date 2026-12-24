package store

import (
	"context"
	"errors"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/jackc/pgx/v5"
)

// ErrNotFound는 고칠 기록이 없는 경우다.
var ErrNotFound = errors.New("not found")

// source는 관리자 화면의 구분이다. 지수는 시장과 따로 센다.
const source = "CASE WHEN i.kind = 'INDEX' THEN 'INDEX' ELSE i.calendar END"

// Total은 한 구분에서 받고 있는 것의 수다.
type Total struct {
	Through *time.Time // 지수는 가장 뒤처진 것의 마지막 날
	Count   int
	Failed  int // 마지막으로 받을 때 실패한 것
}

// Totals는 국내, 미국, 지수의 수다. 국내는 상장된 종목을, 나머지는 받고 있는 것을 센다.
func (s *Store) Totals(ctx context.Context) (map[string]Total, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT 'KR', (SELECT max(date) FROM market_days WHERE calendar = 'KR' AND state = 'OPEN'),
		       (SELECT count(*) FROM instruments WHERE calendar = 'KR' AND kind <> 'INDEX' AND listed), 0
		UNION ALL
		SELECT 'US', (SELECT max(date) FROM market_days WHERE calendar = 'US' AND state = 'OPEN'),
		       count(*), count(*) FILTER (WHERE c.attempts > 0)
		FROM collections c JOIN instruments i ON i.id = c.instrument_id WHERE i.kind <> 'INDEX'
		UNION ALL
		SELECT 'INDEX', CASE WHEN bool_and(have.last IS NOT NULL) THEN min(have.last) END,
		       count(*), count(*) FILTER (WHERE c.attempts > 0)
		FROM instruments i
		LEFT JOIN collections c ON c.instrument_id = i.id
		CROSS JOIN LATERAL (SELECT max(date) AS last FROM raw_prices r WHERE r.instrument_id = i.id) have
		WHERE i.kind = 'INDEX'`)
	if err != nil {
		return nil, err
	}
	totals := map[string]Total{}
	var name string
	var total Total
	_, err = pgx.ForEachRow(rows, []any{&name, &total.Through, &total.Count, &total.Failed}, func() error {
		totals[name] = total
		return nil
	})
	return totals, err
}

// FirstMissingKRDay는 first부터 last까지의 평일 가운데 받지도, 쉰 날로 알지도 못한 첫날이다. 없으면 nil이다.
func (s *Store) FirstMissingKRDay(ctx context.Context, first, last time.Time) (day *time.Time, err error) {
	err = s.DB.QueryRow(ctx, `
		SELECT min(day)::date FROM generate_series($1::date, $2::date, interval '1 day') AS day
		LEFT JOIN market_days m ON m.calendar = 'KR' AND m.date = day::date
		WHERE extract(isodow FROM day) < 6 AND coalesce(m.state, 'EMPTY') = 'EMPTY'`, first, last).Scan(&day)
	return day, err
}

// Failure는 마지막으로 받을 때 실패한 시계열이다.
type Failure struct {
	SeriesKey     string
	Name          string
	Reason        string
	Attempts      int
	Stopped       bool // 스스로 다시 시도하지 않는다
	LastFailedAt  *time.Time
	NextAttemptAt time.Time
}

// Failures는 멈춘 것부터, 최근에 실패한 순서로 준다.
func (s *Store) Failures(ctx context.Context, limit int) ([]Failure, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT i.series_key, i.name, coalesce(c.last_error, ''), c.attempts, c.state = 'FAILED', c.last_failed_at, c.next_attempt_at
		FROM collections c JOIN instruments i ON i.id = c.instrument_id
		WHERE c.attempts > 0
		ORDER BY c.state = 'FAILED' DESC, c.last_failed_at DESC NULLS LAST, i.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Failure])
}

// Retry는 실패한 것을 바로 다시 받게 한다. keys가 비어 있으면 그 구분의 모두다.
func (s *Store) Retry(ctx context.Context, name string, keys []string, now time.Time) (int, error) {
	tag, err := s.DB.Exec(ctx, `
		UPDATE collections c
		SET state = CASE WHEN c.state = 'FAILED' THEN 'QUEUED' ELSE c.state END, attempts = 0, next_attempt_at = $3
		FROM instruments i
		WHERE i.id = c.instrument_id AND c.attempts > 0 AND `+source+` = $1 AND (cardinality($2::text[]) = 0 OR i.series_key = ANY($2))`,
		name, append([]string{}, keys...), now)
	return int(tag.RowsAffected()), err
}

// SplitRecord는 관리자 화면의 분할 기록이다.
type SplitRecord struct {
	ID             string
	SeriesKey      string
	Name           string
	Date           time.Time
	Kind           string
	From, To       float64
	Source         string
	State          string
	DecidedByAdmin bool
	UpdatedAt      time.Time
}

const splitColumns = `s.id, i.series_key, i.name, s.date, s.kind, s.from_quantity, s.to_quantity, s.source, s.state,
	s.decided_by_admin, s.updated_at`

// Splits는 확인이 필요한 것부터, 최근에 바뀐 순서로 준다. query가 있으면 종목 이름과 코드로 찾는다.
func (s *Store) Splits(ctx context.Context, query string, limit int) ([]SplitRecord, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT `+splitColumns+` FROM splits s JOIN instruments i ON i.id = s.instrument_id
		WHERE $1 = '' OR position($1 IN lower(i.ticker)) = 1 OR position($1 IN i.search_name) > 0
		ORDER BY s.state = 'REVIEW' DESC, s.updated_at DESC, s.date DESC, s.id LIMIT $2`, market.SearchName(query), limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SplitRecord])
}

// DecideSplit은 관리자의 결정을 적고 화면용 가격을 다시 만든다. 다음 수집이 되돌리지 않는다.
func (s *Store) DecideSplit(ctx context.Context, id string, applied bool) (*SplitRecord, error) {
	state := stateApplied
	if !applied {
		state = "CANCELLED"
	}
	return s.decide(ctx, `
		UPDATE splits SET state = $2, decided_by_admin = true, updated_at = now(), unannounced = true
		WHERE id = $1 RETURNING id`, id, state)
}

// PutSplit은 공급원이 알려 주지 않은 분할을 관리자가 적거나, 그날의 기록을 고친다.
func (s *Store) PutSplit(ctx context.Context, seriesKey string, record market.Split) (*SplitRecord, error) {
	return s.decide(ctx, `
		INSERT INTO splits (instrument_id, date, kind, from_quantity, to_quantity, source, state, decided_by_admin)
		SELECT id, $2, 'SPLIT', $3, $4, 'ADMIN', 'APPLIED', true FROM instruments WHERE series_key = $1 AND kind <> 'INDEX'
		ON CONFLICT (instrument_id, date) DO UPDATE
		SET kind = excluded.kind, from_quantity = excluded.from_quantity, to_quantity = excluded.to_quantity,
		    source = excluded.source, state = excluded.state, decided_by_admin = true, updated_at = now(), unannounced = true
		RETURNING id`, seriesKey, record.Date, record.From, record.To)
}

func (s *Store) decide(ctx context.Context, sql string, args ...any) (*SplitRecord, error) {
	var record SplitRecord
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		var id, name string
		if err := tx.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			"SELECT "+splitColumns+" FROM splits s JOIN instruments i ON i.id = s.instrument_id WHERE s.id = $1", id)
		if err != nil {
			return err
		}
		if record, err = pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[SplitRecord]); err != nil {
			return err
		}
		var instrumentID int
		if err := tx.QueryRow(ctx, "SELECT i.id, "+source+" FROM instruments i WHERE i.series_key = $1", record.SeriesKey).
			Scan(&instrumentID, &name); err != nil {
			return err
		}
		changed, err := rebuild(ctx, tx, instrumentID)
		if err != nil {
			return err
		}
		if changed {
			if err := bumpSeries(ctx, tx, name, instrumentID); err != nil {
				return err
			}
		}
		return announceSplits(ctx, tx)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &record, err
}
