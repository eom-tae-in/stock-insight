package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/metrics"
	"github.com/jackc/pgx/v5"
)

// ErrRevisionChanged는 쪽을 나눠 읽는 동안 가격이 다시 만들어진 경우다.
var ErrRevisionChanged = errors.New("prices were rebuilt")

// Listing은 조회용 종목 정보다.
type Listing struct {
	ID                  int
	SeriesKey           string
	Calendar            string
	Kind                string
	Ticker              string
	Name                string
	Market              *string
	Leveraged           bool
	Listed              bool
	MarketCap           *float64
	AverageTradingValue *float64
}

const listingColumns = `i.id, i.series_key, i.calendar, i.kind, i.ticker, i.name, i.market, i.leveraged, i.listed,
	i.market_cap, i.average_trading_value`

func (s *Store) listings(ctx context.Context, sql string, args ...any) ([]Listing, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Listing])
}

// Search는 상장된 종목을 코드와 이름으로 찾는다. 코드가 같은 것, 코드나 이름이 그 말로 시작하는 것, 이름에 든 것 순서다.
// 이름이 둘인 종목은 search_name에 |로 이어져 있다.
func (s *Store) Search(ctx context.Context, query string, limit int) ([]Listing, error) {
	name := market.SearchName(query)
	if name == "" {
		return nil, nil
	}
	pattern := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(name)
	return s.listings(ctx, `
		SELECT `+listingColumns+` FROM instruments i
		WHERE i.listed AND i.kind <> 'INDEX' AND (lower(i.ticker) LIKE $2 || '%' OR i.search_name LIKE '%' || $2 || '%')
		ORDER BY lower(i.ticker) = $1 DESC, '|' || i.search_name || '|' LIKE '%|' || $2 || '|%' DESC,
		         (lower(i.ticker) LIKE $2 || '%' OR '|' || i.search_name LIKE '%|' || $2 || '%') DESC,
		         i.kind <> 'STOCK', i.market_cap DESC NULLS LAST, length(i.name), i.ticker
		LIMIT $3`, name, pattern, limit)
}

// ByKeys는 있는 것만 준다. 지수도 들어 있다.
func (s *Store) ByKeys(ctx context.Context, keys []string) ([]Listing, error) {
	return s.listings(ctx, "SELECT "+listingColumns+" FROM instruments i WHERE i.series_key = ANY($1) ORDER BY i.id", keys)
}

// ListCountry는 after보다 번호가 큰 상장 종목을 번호순으로 준다.
func (s *Store) ListCountry(ctx context.Context, country string, after, limit int) ([]Listing, error) {
	return s.listings(ctx, `
		SELECT `+listingColumns+` FROM instruments i
		WHERE i.calendar = $1 AND i.kind <> 'INDEX' AND i.listed AND i.id > $2 ORDER BY i.id LIMIT $3`,
		country, after, limit)
}

// Collection은 수집 상태다. 미국 시계열에만 있다.
type Collection struct {
	State         string
	LastSuccessAt *time.Time
	Subscribed    bool // 활성 구독이 있어 날마다 갱신한다
}

// Series는 한 시계열을 계산하는 데 필요한 것을 모은 것이다.
type Series struct {
	Prices     []metrics.Price
	Halted     map[time.Time]bool
	Splits     []market.Split
	Collection *Collection
}

// ReadSeries는 from부터의 가격을 읽는다. Splits에는 분할과 병합만 있고 권리락은 가격에만 반영돼 있다.
func (s *Store) ReadSeries(ctx context.Context, instrumentID int, from time.Time) (*Series, error) {
	series := &Series{Halted: map[time.Time]bool{}}
	// 가격과 분할을 따로 읽는 사이에 다시 만들어지지 않게 한 시점의 것을 읽는다.
	err := pgx.BeginTxFunc(ctx, s.DB, snapshot, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT p.date, p.open, p.high, p.low, p.close, p.volume, r.close
			FROM prices p JOIN raw_prices r USING (instrument_id, date)
			WHERE p.instrument_id = $1 AND p.date >= $2 ORDER BY p.date`, instrumentID, from)
		if err != nil {
			return err
		}
		if series.Prices, err = pgx.CollectRows(rows, pgx.RowToStructByPos[metrics.Price]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx,
			"SELECT date FROM raw_prices WHERE instrument_id = $1 AND date >= $2 AND open IS NULL", instrumentID, from)
		if err != nil {
			return err
		}
		halted, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
		if err != nil {
			return err
		}
		for _, date := range halted {
			series.Halted[date] = true
		}
		rows, err = tx.Query(ctx, `
			SELECT date, from_quantity, to_quantity FROM splits
			WHERE instrument_id = $1 AND date >= $2 AND kind = 'SPLIT' AND state = 'APPLIED' ORDER BY date`,
			instrumentID, from)
		if err != nil {
			return err
		}
		if series.Splits, err = pgx.CollectRows(rows, pgx.RowToStructByPos[market.Split]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			SELECT c.state, c.last_success_at, EXISTS (
			    SELECT 1 FROM subscriptions s WHERE s.series_key = i.series_key AND s.active)
			FROM collections c JOIN instruments i ON i.id = c.instrument_id
			WHERE c.instrument_id = $1`, instrumentID)
		if err != nil {
			return err
		}
		collection, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[Collection])
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		series.Collection = &collection
		return err
	})
	return series, err
}

var snapshot = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// Calendar는 시장이 열린 날과 쉰 날이다.
type Calendar struct {
	days map[time.Time]string
	// Latest는 데이터가 들어온 마지막 날, ArrivedAt은 그것을 받은 때다. 없으면 nil이다.
	Latest, ArrivedAt *time.Time
}

// ReadCalendar는 from부터의 달력을 읽는다.
func (s *Store) ReadCalendar(ctx context.Context, name string, from time.Time) (*Calendar, error) {
	rows, err := s.DB.Query(ctx,
		"SELECT date, state, checked_at FROM market_days WHERE calendar = $1 AND date >= $2 ORDER BY date", name, from)
	if err != nil {
		return nil, err
	}
	calendar := &Calendar{days: map[time.Time]string{}}
	var date time.Time
	var state string
	var checkedAt *time.Time
	_, err = pgx.ForEachRow(rows, []any{&date, &state, &checkedAt}, func() error {
		calendar.days[date] = state
		if state == "OPEN" {
			latest := date
			calendar.Latest, calendar.ArrivedAt = &latest, checkedAt
		}
		return nil
	})
	return calendar, err
}

// Opens는 시장이 열렸거나 열릴 예정인 날이다.
func (c *Calendar) Opens(date time.Time) bool {
	switch c.days[date] {
	case "OPEN":
		return true
	case "CLOSED":
		return false
	default:
		return market.IsWeekday(date)
	}
}

// Between은 first부터 last까지 열린 날이다. except에 있는 날은 뺀다.
func (c *Calendar) Between(first, last time.Time, except map[time.Time]bool) []time.Time {
	var days []time.Time
	for date := first; !date.After(last); date = date.AddDate(0, 0, 1) {
		if c.Opens(date) && !except[date] {
			days = append(days, date)
		}
	}
	return days
}

// Next는 date 다음에 열리는 날이다.
func (c *Calendar) Next(date time.Time) time.Time {
	for date = date.AddDate(0, 0, 1); !c.Opens(date); date = date.AddDate(0, 0, 1) {
	}
	return date
}

// Closes는 한 종목의 일별 종가다.
type Closes struct {
	ID        int
	SeriesKey string
	Dates     []time.Time
	Values    []float64
}

// ClosingPrices는 국내 상장 종목의 화면용 종가와 그 판을 준다. want가 0이 아니고 지금 판과 다르면 ErrRevisionChanged다.
func (s *Store) ClosingPrices(
	ctx context.Context, from time.Time, want int64, after, limit int,
) (revision int64, items []Closes, err error) {
	err = pgx.BeginTxFunc(ctx, s.DB, snapshot, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx,
			"SELECT revision FROM market_revisions WHERE market = 'KR'").Scan(&revision); err != nil {
			return err
		}
		if want != 0 && want != revision {
			return ErrRevisionChanged
		}
		rows, err := tx.Query(ctx, `
			SELECT i.id, i.series_key, coalesce(p.dates, '{}'), coalesce(p.closes, '{}')
			FROM (SELECT id, series_key FROM instruments
			      WHERE calendar = 'KR' AND kind <> 'INDEX' AND listed AND id > $1 ORDER BY id LIMIT $2) i
			LEFT JOIN LATERAL (
			    SELECT array_agg(date ORDER BY date) AS dates, array_agg(close ORDER BY date) AS closes
			    FROM prices WHERE instrument_id = i.id AND date >= $3) p ON true
			ORDER BY i.id`, after, limit, from)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Closes])
		return err
	})
	return revision, items, err
}

// Request는 미국 종목의 수집을 줄에 넣는다. 이미 있거나 받는 중이면 created가 false다. 실패했던 것은 다시 넣는다.
func (s *Store) Request(ctx context.Context, instrumentID int, now time.Time) (state string, created bool, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		today := market.DateIn(now, market.Seoul)
		tag, err := tx.Exec(ctx, `
			INSERT INTO collections (instrument_id, state, next_attempt_at, last_used_on) VALUES ($1, 'QUEUED', $2, $3)
			ON CONFLICT (instrument_id) DO UPDATE SET state = 'QUEUED', attempts = 0, next_attempt_at = $2
			WHERE collections.state = 'FAILED'`, instrumentID, now, today)
		if err != nil {
			return err
		}
		created = tag.RowsAffected() > 0
		if _, err := tx.Exec(ctx,
			"UPDATE collections SET last_used_on = $2 WHERE instrument_id = $1 AND last_used_on < $2",
			instrumentID, today); err != nil {
			return err
		}
		return tx.QueryRow(ctx, "SELECT state FROM collections WHERE instrument_id = $1", instrumentID).Scan(&state)
	})
	return state, created, err
}

// HasCollection은 수집을 새로 시작하지 않아도 되는지 본다.
func (s *Store) HasCollection(ctx context.Context, instrumentID int) (exists bool, err error) {
	err = s.DB.QueryRow(ctx,
		"SELECT EXISTS (SELECT 1 FROM collections WHERE instrument_id = $1 AND state <> 'FAILED')", instrumentID).Scan(&exists)
	return exists, err
}
