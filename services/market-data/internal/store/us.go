package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/yahoo"
	"github.com/jackc/pgx/v5"
)

// ErrListShrank는 새 종목 목록이 갑자기 줄어 믿을 수 없는 경우다.
var ErrListShrank = errors.New("symbol list shrank too much")

// SaveUSInstruments는 미국 종목 목록을 바꾼다. 목록에서 사라진 종목은 상장 폐지로 적고 가격은 남긴다.
func (s *Store) SaveUSInstruments(ctx context.Context, list []market.Instrument, today time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var listed int
		if err := tx.QueryRow(ctx,
			"SELECT count(*) FROM instruments WHERE calendar = 'US' AND kind <> 'INDEX' AND listed").Scan(&listed); err != nil {
			return err
		}
		if len(list) == 0 || len(list) < listed*8/10 {
			return fmt.Errorf("%w: %d → %d", ErrListShrank, listed, len(list))
		}
		if _, err := tx.Exec(ctx, `
			CREATE TEMP TABLE incoming (
				series_key text, kind text, ticker text, name text, search_name text, source_symbol text,
				market text, leveraged boolean
			) ON COMMIT DROP`); err != nil {
			return err
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"incoming"}, []string{
			"series_key", "kind", "ticker", "name", "search_name", "source_symbol", "market", "leveraged",
		}, pgx.CopyFromSlice(len(list), func(i int) ([]any, error) {
			it := list[i]
			return []any{
				it.SeriesKey, it.Kind, it.Ticker, it.Name, market.SearchName(it.Name), it.SourceSymbol, it.Market, it.Leveraged,
			}, nil
		})); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO instruments (series_key, calendar, kind, ticker, name, search_name, source_symbol, market,
			                         leveraged, listed, last_seen)
			SELECT DISTINCT ON (series_key) series_key, 'US', kind, ticker, name, search_name, source_symbol, market,
			       leveraged, true, $1
			FROM incoming
			ON CONFLICT (series_key) DO UPDATE
			SET kind = excluded.kind, name = excluded.name, search_name = excluded.search_name,
			    source_symbol = excluded.source_symbol, market = excluded.market, leveraged = excluded.leveraged,
			    listed = true, last_seen = excluded.last_seen`, today); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE instruments i SET listed = false
			WHERE calendar = 'US' AND kind <> 'INDEX' AND listed
			  AND NOT EXISTS (SELECT 1 FROM incoming n WHERE n.series_key = i.series_key)`)
		return err
	})
}

// Task는 받아야 할 미국 시계열 하나다.
type Task struct {
	InstrumentID int
	SeriesKey    string
	Symbol       string
	IsIndex      bool
	Attempts     int
	FirstDate    *time.Time // 가진 가격의 첫날과 마지막 날. 없으면 처음 받는다
	LastDate     *time.Time
	LastFullAt   *time.Time
	Ignored      []time.Time // 관리자가 취소한 분할
}

// NextTask는 지금 받을 시계열을 하나 고른다. 없으면 nil이다.
// 새로 부탁받은 것이 먼저고, 그다음은 expected까지 들어오지 않은 지수와 구독이 있는 종목이다.
func (s *Store) NextTask(ctx context.Context, expected, now time.Time) (*Task, error) {
	var task Task
	err := s.DB.QueryRow(ctx, `
		SELECT i.id, i.series_key, i.source_symbol, i.kind = 'INDEX', c.attempts, have.first, have.last, c.last_full_at,
		       ARRAY(SELECT s.date FROM splits s
		             WHERE s.instrument_id = i.id AND s.state = 'CANCELLED' AND s.decided_by_admin)
		FROM collections c
		JOIN instruments i ON i.id = c.instrument_id
		CROSS JOIN LATERAL (
		    SELECT min(date) AS first, max(date) AS last FROM raw_prices r WHERE r.instrument_id = i.id) have
		WHERE c.next_attempt_at <= $2
		  AND (c.state IN ('QUEUED', 'COLLECTING')
		       OR (c.state = 'READY' AND i.listed AND (have.last IS NULL OR have.last < $1)
		           AND (i.kind = 'INDEX' OR EXISTS (
		               SELECT 1 FROM subscriptions s WHERE s.series_key = i.series_key AND s.active))))
		ORDER BY c.state = 'READY', i.kind <> 'INDEX', c.next_attempt_at, i.id
		LIMIT 1`, expected, now).Scan(&task.InstrumentID, &task.SeriesKey, &task.Symbol, &task.IsIndex, &task.Attempts,
		&task.FirstDate, &task.LastDate, &task.LastFullAt, &task.Ignored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &task, nil
}

// ExpectedUSDay는 settled까지의 날 가운데 미국 시장이 열렸을 마지막 날이다.
func (s *Store) ExpectedUSDay(ctx context.Context, settled time.Time) (day time.Time, err error) {
	err = s.DB.QueryRow(ctx, `
		SELECT max(day)::date FROM generate_series($1::date - 14, $1::date, interval '1 day') AS day
		LEFT JOIN market_days m ON m.calendar = 'US' AND m.date = day::date
		WHERE extract(isodow FROM day) < 6 AND m.state IS DISTINCT FROM 'CLOSED'`, settled).Scan(&day)
	return day, err
}

// MarkCollecting은 받기 시작했다고 적는다. 갱신은 화면에 있는 값을 그대로 쓰므로 바꾸지 않는다.
func (s *Store) MarkCollecting(ctx context.Context, task *Task) error {
	_, err := s.DB.Exec(ctx,
		"UPDATE collections SET state = 'COLLECTING' WHERE instrument_id = $1 AND state = 'QUEUED'", task.InstrumentID)
	return err
}

// SaveHistory는 받은 가격과 분할을 저장하고 화면용 가격을 다시 만든다.
// next는 기다리던 날이 아직 들어오지 않았을 때 다시 물어볼 때다.
func (s *Store) SaveHistory(ctx context.Context, task *Task, history *yahoo.History, from, now, next time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if err := saveBars(ctx, tx, task.InstrumentID, history.Bars); err != nil {
			return err
		}
		dates := make([]time.Time, 0, len(history.Splits))
		for _, received := range history.Splits {
			dates = append(dates, received.Date)
			record := split{task.InstrumentID, received, "SPLIT", "YAHOO", stateApplied}
			if _, err := putSplit(ctx, tx, record); err != nil {
				return err
			}
		}
		// 같은 기간을 다시 받았는데 사라진 분할은 공급원이 정정한 것이다.
		if _, err := tx.Exec(ctx, `
			UPDATE splits SET state = 'CANCELLED', updated_at = now(), unannounced = true
			WHERE instrument_id = $1 AND source = 'YAHOO' AND state = 'APPLIED' AND NOT decided_by_admin
			  AND date > $2 AND NOT date = ANY($3)`, task.InstrumentID, from, dates); err != nil {
			return err
		}
		changed, err := rebuild(ctx, tx, task.InstrumentID)
		if err != nil {
			return err
		}
		if task.Symbol == "^GSPC" {
			if err := saveUSCalendar(ctx, tx, history.Bars, now); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `
			UPDATE collections
			SET state = 'READY', attempts = 0, last_error = NULL, last_success_at = $2, next_attempt_at = $3,
			    last_full_at = CASE WHEN $4 THEN $2 ELSE last_full_at END
			WHERE instrument_id = $1`, task.InstrumentID, now, next, task.NeedsFull(now))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errors.New("받는 사이에 지워졌다")
		}
		if _, err := tx.Exec(ctx, `
			UPDATE instruments SET average_trading_value = (
			    SELECT avg(trading_value) FROM (
			        SELECT trading_value FROM raw_prices WHERE instrument_id = $1 ORDER BY date DESC LIMIT 20) recent)
			WHERE id = $1 AND kind <> 'INDEX'`, task.InstrumentID); err != nil {
			return err
		}
		if changed {
			name := marketUS
			if task.IsIndex {
				name = marketIndex
			}
			if err := bumpSeries(ctx, tx, name, task.InstrumentID); err != nil {
				return err
			}
		}
		return announceSplits(ctx, tx)
	})
}

// NeedsFull은 처음이거나 통째로 받은 지 일주일이 지났으면 true다.
func (t *Task) NeedsFull(now time.Time) bool {
	return t.LastDate == nil || t.LastFullAt == nil || now.Sub(*t.LastFullAt) >= 7*24*time.Hour
}

// Contradicts는 이미 가진 날의 종가와 1% 넘게 다른 것이 있는지 본다. 전에 받을 때 분할이 가격에는 반영되고
// 기록에는 없었으면 이렇게 된다. 그러면 가진 기간을 모두 다시 받아야 한다.
func (s *Store) Contradicts(ctx context.Context, task *Task, bars []market.Bar) (found bool, err error) {
	dates, closes := make([]time.Time, len(bars)), make([]float64, len(bars))
	for i, bar := range bars {
		dates[i], closes[i] = bar.Date, bar.Close
	}
	err = s.DB.QueryRow(ctx, `
		SELECT EXISTS (
		    SELECT 1 FROM unnest($2::date[], $3::float8[]) AS n(date, close)
		    JOIN raw_prices r ON r.instrument_id = $1 AND r.date = n.date
		    WHERE abs(r.close - n.close) > n.close * 0.01)`, task.InstrumentID, dates, closes).Scan(&found)
	return found, err
}

func saveBars(ctx context.Context, tx pgx.Tx, instrumentID int, bars []market.Bar) error {
	if _, err := tx.Exec(ctx,
		"CREATE TEMP TABLE incoming (LIKE raw_prices INCLUDING DEFAULTS) ON COMMIT DROP"); err != nil {
		return err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"incoming"},
		[]string{"instrument_id", "date", "open", "high", "low", "close", "volume", "trading_value"},
		pgx.CopyFromSlice(len(bars), func(i int) ([]any, error) {
			b := bars[i]
			return []any{instrumentID, b.Date, b.Open, b.High, b.Low, b.Close, b.Volume, b.TradingValue}, nil
		})); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO raw_prices SELECT * FROM incoming"+onRawConflict)
	return err
}

// saveUSCalendar는 S&P 500이 거래된 날을 미국 시장이 열린 날로 본다.
func saveUSCalendar(ctx context.Context, tx pgx.Tx, bars []market.Bar, now time.Time) error {
	if len(bars) == 0 {
		return nil
	}
	dates := make([]time.Time, len(bars))
	for i, bar := range bars {
		dates[i] = bar.Date
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO market_days (calendar, date, state, checked_at)
		SELECT 'US', day::date, CASE WHEN day::date = ANY($1) THEN 'OPEN' ELSE 'CLOSED' END, $4
		FROM generate_series($2::date, $3::date, interval '1 day') AS day
		WHERE extract(isodow FROM day) < 6 OR day::date = ANY($1)
		ON CONFLICT (calendar, date) DO UPDATE SET state = excluded.state, checked_at = excluded.checked_at`,
		dates, dates[0], slices.MaxFunc(dates, time.Time.Compare), now)
	return err
}

// Fail은 실패를 적고 다시 시도할 때를 정한다. 처음 받는 것이 giveUp이면 FAILED로 멈춘다.
func (s *Store) Fail(ctx context.Context, task *Task, reason error, now, next time.Time, giveUp bool) error {
	_, err := s.DB.Exec(ctx, `
		UPDATE collections
		SET attempts = attempts + 1, last_error = $2, next_attempt_at = $3, last_failed_at = $5,
		    state = CASE WHEN state = 'READY' THEN 'READY' WHEN $4 THEN 'FAILED' ELSE 'QUEUED' END
		WHERE instrument_id = $1`, task.InstrumentID, reason.Error(), next, giveUp, now)
	return err
}

// Requeue는 받지 못한 것을 줄에 그대로 돌려놓는다. 공급원이 막은 것은 종목의 실패로 세지 않는다.
func (s *Store) Requeue(ctx context.Context, task *Task) error {
	_, err := s.DB.Exec(ctx,
		"UPDATE collections SET state = 'QUEUED' WHERE instrument_id = $1 AND state = 'COLLECTING'", task.InstrumentID)
	return err
}

// Block은 공급원이 막았다고 적는다. 이어서 막힐수록 오래 쉰다.
func (s *Store) Block(ctx context.Context, provider string, now time.Time, waits []time.Duration) (until time.Time, err error) {
	var failures int
	if err = s.DB.QueryRow(ctx,
		"SELECT coalesce(max(failures), 0) FROM provider_blocks WHERE provider = $1", provider).Scan(&failures); err != nil {
		return until, err
	}
	until = now.Add(waits[min(failures, len(waits)-1)])
	_, err = s.DB.Exec(ctx, `
		INSERT INTO provider_blocks (provider, failures, blocked_until) VALUES ($1, $2, $3)
		ON CONFLICT (provider) DO UPDATE SET failures = excluded.failures, blocked_until = excluded.blocked_until`,
		provider, failures+1, until)
	return until, err
}

// Unblock은 공급원이 다시 응답했다고 적는다.
func (s *Store) Unblock(ctx context.Context, provider string) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM provider_blocks WHERE provider = $1", provider)
	return err
}

// BlockedUntil은 쉬는 중이면 끝나는 때, 아니면 지난 시각이다.
func (s *Store) BlockedUntil(ctx context.Context, provider string) (until time.Time, err error) {
	err = s.DB.QueryRow(ctx,
		"SELECT coalesce(max(blocked_until), 'epoch') FROM provider_blocks WHERE provider = $1", provider).Scan(&until)
	return until, err
}
