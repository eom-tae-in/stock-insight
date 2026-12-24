package store

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/fsc"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/jackc/pgx/v5"
)

// 다시 물어볼 휴장일의 범위. 늦게 들어온 날을 쉰 날로 굳히지 않는다.
const recheckClosedDays = 10

// DaysToAsk는 first부터 last까지의 평일 가운데 아직 받지 못한 날이다. 오래된 날부터 준다.
func (s *Store) DaysToAsk(ctx context.Context, first, last, now time.Time) ([]time.Time, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT day::date
		FROM generate_series($1::date, $2::date, interval '1 day') AS day
		LEFT JOIN market_days m ON m.calendar = 'KR' AND m.date = day::date
		WHERE extract(isodow FROM day) < 6
		  AND (m.state IS NULL OR m.state = 'EMPTY'
		       OR (m.state = 'CLOSED' AND m.date > $2::date - $3::int
		           AND (m.checked_at IS NULL OR m.checked_at < $4::timestamptz - interval '20 hours')))
		ORDER BY day`, first, last, recheckClosedDays, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[time.Time])
}

// MarkEmpty는 물었지만 데이터가 없던 날을 적는다. 뒤의 거래일이 이미 들어왔으면 쉰 날이다.
func (s *Store) MarkEmpty(ctx context.Context, date, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var state string
		err := tx.QueryRow(ctx, `
			INSERT INTO market_days (calendar, date, state, checked_at)
			SELECT 'KR', $1, CASE WHEN EXISTS (
			    SELECT 1 FROM market_days WHERE calendar = 'KR' AND state = 'OPEN' AND date > $1
			) THEN 'CLOSED' ELSE 'EMPTY' END, $2
			ON CONFLICT (calendar, date) DO UPDATE
			SET checked_at = excluded.checked_at,
			    state = CASE WHEN market_days.state = 'EMPTY' THEN excluded.state ELSE market_days.state END
			RETURNING state`, date, now).Scan(&state)
		if err != nil || state != "CLOSED" {
			return err
		}
		// 쉰 날로 정해지면 다음 거래일을 바로 앞 거래일과 비교할 수 있다.
		return s.refreshDays(ctx, tx, false, nextOpen(ctx, tx, date))
	})
}

// SaveDay는 국내 하루치를 저장하고 분할을 찾아 화면용 가격까지 만든다. 다시 저장해도 결과가 같다.
func (s *Store) SaveDay(ctx context.Context, day *fsc.Day, now time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			CREATE TEMP TABLE incoming (
				series_key text, kind text, ticker text, name text, search_name text, source_symbol text,
				market text, leveraged boolean, market_cap double precision,
				open double precision, high double precision, low double precision, close double precision,
				volume double precision, trading_value double precision, change double precision,
				listed_shares double precision
			) ON COMMIT DROP`); err != nil {
			return err
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"incoming"}, []string{
			"series_key", "kind", "ticker", "name", "search_name", "source_symbol", "market", "leveraged", "market_cap",
			"open", "high", "low", "close", "volume", "trading_value", "change", "listed_shares",
		}, pgx.CopyFromSlice(len(day.Stocks), func(i int) ([]any, error) {
			it, bar := day.Stocks[i].Instrument, day.Stocks[i].Bar
			open, high, low := ohl(bar)
			return []any{
				it.SeriesKey, it.Kind, it.Ticker, it.Name, market.SearchName(it.Name), it.SourceSymbol, it.Market,
				it.Leveraged, it.MarketCap, open, high, low, bar.Close, bar.Volume, bar.TradingValue, bar.Change,
				bar.ListedShares,
			}, nil
		}))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO instruments (series_key, calendar, kind, ticker, name, search_name, source_symbol, market,
			                         leveraged, market_cap, listed, last_seen)
			SELECT series_key, 'KR', kind, ticker, name, search_name, source_symbol, market, leveraged, market_cap,
			       false, $1
			FROM incoming
			ON CONFLICT (series_key) DO UPDATE
			SET kind = excluded.kind, name = excluded.name, search_name = excluded.search_name,
			    market = excluded.market, leveraged = excluded.leveraged, market_cap = excluded.market_cap,
			    last_seen = excluded.last_seen
			WHERE instruments.last_seen <= excluded.last_seen`, day.Date); err != nil {
			return err
		}
		saved, err := tx.Exec(ctx, `
			INSERT INTO raw_prices (instrument_id, date, open, high, low, close, volume, trading_value, change, listed_shares)
			SELECT i.id, $1, n.open, n.high, n.low, n.close, n.volume, n.trading_value, n.change, n.listed_shares
			FROM incoming n JOIN instruments i USING (series_key)`+onRawConflict, day.Date)
		if err != nil {
			return err
		}
		indexSaved := int64(0)
		for _, quote := range day.Indexes {
			tag, err := tx.Exec(ctx, `
				INSERT INTO raw_prices (instrument_id, date, open, high, low, close, volume, trading_value, change)
				SELECT id, $2, $3, $4, $5, $6, $7, $8, $9 FROM instruments
				WHERE kind = 'INDEX' AND calendar = 'KR' AND source_symbol = $1`+onRawConflict,
				quote.Instrument.SourceSymbol, day.Date, quote.Bar.Open, quote.Bar.High, quote.Bar.Low, quote.Bar.Close,
				quote.Bar.Volume, quote.Bar.TradingValue, quote.Bar.Change)
			if err != nil {
				return err
			}
			indexSaved += tag.RowsAffected()
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO market_days (calendar, date, state, checked_at) VALUES ('KR', $1, 'OPEN', $2)
			ON CONFLICT (calendar, date) DO UPDATE SET state = 'OPEN', checked_at = excluded.checked_at`,
			day.Date, now); err != nil {
			return err
		}
		// 방금 물었는데 비어 있던 앞날은 쉰 날이다. 오래전에 물은 날은 다시 묻는다.
		if _, err := tx.Exec(ctx, `
			UPDATE market_days SET state = 'CLOSED'
			WHERE calendar = 'KR' AND state = 'EMPTY' AND date < $1 AND checked_at > $2::timestamptz - interval '1 hour'`,
			day.Date, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE instruments SET listed = (last_seen = $1)
			WHERE calendar = 'KR' AND kind <> 'INDEX' AND listed <> (last_seen = $1)
			  AND $1 = (SELECT max(date) FROM market_days WHERE calendar = 'KR' AND state = 'OPEN')`,
			day.Date); err != nil {
			return err
		}
		if indexSaved > 0 {
			if _, err := bump(ctx, tx, marketIndex); err != nil {
				return err
			}
		}
		// 빠졌던 날을 채웠으면 바로 다음 거래일의 비교도 달라진다.
		return s.refreshDays(ctx, tx, saved.RowsAffected() > 0, &day.Date, nextOpen(ctx, tx, day.Date))
	})
}

const onRawConflict = `
	ON CONFLICT (instrument_id, date) DO UPDATE
	SET open = excluded.open, high = excluded.high, low = excluded.low, close = excluded.close,
	    volume = excluded.volume, trading_value = excluded.trading_value, change = excluded.change,
	    listed_shares = excluded.listed_shares
	WHERE (raw_prices.open, raw_prices.high, raw_prices.low, raw_prices.close, raw_prices.volume,
	       raw_prices.trading_value, raw_prices.change, raw_prices.listed_shares)
	      IS DISTINCT FROM
	      (excluded.open, excluded.high, excluded.low, excluded.close, excluded.volume,
	       excluded.trading_value, excluded.change, excluded.listed_shares)`

func ohl(bar market.Bar) (open, high, low *float64) {
	if bar.Halted {
		return nil, nil, nil
	}
	return &bar.Open, &bar.High, &bar.Low
}

func nextOpen(ctx context.Context, tx pgx.Tx, date time.Time) *time.Time {
	var next *time.Time
	// 실패하면 이 트랜잭션의 다음 명령도 실패하므로 여기서는 없는 것으로 본다.
	_ = tx.QueryRow(ctx,
		"SELECT min(date) FROM market_days WHERE calendar = 'KR' AND state = 'OPEN' AND date > $1", date).Scan(&next)
	return next
}

// refreshDays는 그날들의 분할을 다시 찾고 화면용 가격을 맞춘다.
func (s *Store) refreshDays(ctx context.Context, tx pgx.Tx, changed bool, dates ...*time.Time) error {
	stale := map[int]bool{}
	for _, date := range dates {
		if date == nil {
			continue
		}
		ids, err := detectSplits(ctx, tx, *date)
		if err != nil {
			return err
		}
		for _, id := range ids {
			stale[id] = true
		}
		// 뒤에 분할이 없는 종목은 원본과 화면용 가격이 같다. 나머지는 통째로 다시 만든다.
		if _, err := tx.Exec(ctx, `
			INSERT INTO prices (instrument_id, date, open, high, low, close, volume)
			SELECT r.instrument_id, r.date, r.open, r.high, r.low, r.close, r.volume
			FROM instruments i JOIN raw_prices r ON r.instrument_id = i.id AND r.date = $1
			WHERE i.calendar = 'KR' AND r.open IS NOT NULL AND NOT EXISTS (
			    SELECT 1 FROM splits s WHERE s.instrument_id = i.id AND s.state = 'APPLIED' AND s.date > $1)
			ON CONFLICT (instrument_id, date) DO UPDATE
			SET open = excluded.open, high = excluded.high, low = excluded.low, close = excluded.close, volume = excluded.volume
			WHERE (prices.open, prices.high, prices.low, prices.close, prices.volume)
			      IS DISTINCT FROM (excluded.open, excluded.high, excluded.low, excluded.close, excluded.volume)`,
			*date); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			DELETE FROM prices p USING instruments i, raw_prices r
			WHERE i.calendar = 'KR' AND p.instrument_id = i.id AND r.instrument_id = i.id
			  AND p.date = $1 AND r.date = $1 AND r.open IS NULL`, *date); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT s.instrument_id FROM splits s JOIN instruments i ON i.id = s.instrument_id
			WHERE i.calendar = 'KR' AND s.state = 'APPLIED' AND s.date > $1`, *date)
		if err != nil {
			return err
		}
		later, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			return err
		}
		for _, id := range later {
			stale[id] = true
		}
	}
	for id := range stale {
		rebuilt, err := rebuild(ctx, tx, id)
		if err != nil {
			return err
		}
		changed = changed || rebuilt
	}
	if changed {
		if _, err := bump(ctx, tx, marketKR); err != nil {
			return err
		}
	}
	return announceSplits(ctx, tx)
}

// detectSplits는 그날의 기준가(종가 − 전일 대비)가 바로 앞 거래일의 종가와 다른 종목을 찾는다(ADR-0007).
// 기록이 바뀐 종목의 번호를 돌려준다.
func detectSplits(ctx context.Context, tx pgx.Tx, date time.Time) ([]int, error) {
	var previous *time.Time
	var gap bool
	err := tx.QueryRow(ctx, `
		WITH previous AS (
		    SELECT max(date) AS date FROM market_days WHERE calendar = 'KR' AND state = 'OPEN' AND date < $1
		)
		SELECT date, EXISTS (
		    SELECT 1 FROM generate_series(previous.date + 1, $1::date - 1, interval '1 day') AS day
		    LEFT JOIN market_days m ON m.calendar = 'KR' AND m.date = day::date
		    WHERE extract(isodow FROM day) < 6 AND m.state IS DISTINCT FROM 'CLOSED')
		FROM previous`, date).Scan(&previous, &gap)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (previous == nil || gap)) {
		return nil, nil // 사이에 받지 못한 날이 있으면 그날의 등락과 분할을 구분할 수 없다
	}
	if err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		SELECT i.id, i.kind, before.close, today.close - today.change, today.listed_shares / nullif(traded.listed_shares, 0)
		FROM instruments i
		JOIN raw_prices today ON today.instrument_id = i.id AND today.date = $1
		JOIN raw_prices before ON before.instrument_id = i.id AND before.date = $2
		LEFT JOIN LATERAL (
		    -- 거래가 멈춘 동안 주식 수가 먼저 바뀌기도 해서 마지막으로 거래된 날과 비교한다.
		    SELECT listed_shares FROM raw_prices r
		    WHERE r.instrument_id = i.id AND r.date < $1 AND r.open IS NOT NULL ORDER BY r.date DESC LIMIT 1
		) traded ON true
		WHERE i.calendar = 'KR' AND i.kind <> 'INDEX' AND today.open IS NOT NULL
		  AND today.close - today.change > 0 AND today.close - today.change <> before.close`, date, *previous)
	if err != nil {
		return nil, err
	}
	type candidate struct {
		ID          int
		Kind        string
		Close, Base float64
		Shares      *float64
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowToStructByPos[candidate])
	if err != nil {
		return nil, err
	}
	changed, found := []int{}, []int{}
	for _, c := range candidates {
		kind, state, from, to, ok := classify(c.Kind, c.Close, c.Base, c.Shares)
		if !ok {
			continue
		}
		found = append(found, c.ID)
		updated, err := putSplit(ctx, tx, split{c.ID, market.Split{Date: date, From: from, To: to}, kind, "FSC", state})
		if err != nil {
			return nil, err
		}
		if updated {
			changed = append(changed, c.ID)
		}
	}
	// 공급원이 값을 고쳐 더는 분할로 보이지 않는 기록을 거둔다.
	rows, err = tx.Query(ctx, `
		UPDATE splits SET state = 'CANCELLED', updated_at = now(), unannounced = true
		WHERE date = $1 AND source = 'FSC' AND state <> 'CANCELLED' AND NOT decided_by_admin
		  AND NOT instrument_id = ANY($2)
		RETURNING instrument_id`, date, found)
	if err != nil {
		return nil, err
	}
	withdrawn, err := pgx.CollectRows(rows, pgx.RowTo[int])
	return append(changed, withdrawn...), err
}

// classify는 기준가가 달라진 이유를 나눈다.
//
//   - 주식 수가 같은 비율로 바뀌었으면 분할이나 병합이다. 비율은 호가 단위로 잘린 기준가 대신 주식 수에서 얻는다.
//   - 주식 수가 그대로이고 기준가만 내려갔으면 권리락이다.
//   - 둘이 맞지 않으면(인적 분할 등) 사람이 확인할 때까지 가격에 반영하지 않는다.
//   - ETF와 ETN은 주식 수가 날마다 바뀌므로 정수 비율만 분할로 본다. 작은 차이는 분배금일 수 있어 넘긴다.
func classify(kind string, close, base float64, shares *float64) (splitKind, state string, from, to float64, ok bool) {
	ratio := close / base
	unknown := func() (string, string, float64, float64, bool) {
		return "UNKNOWN", stateReview, 1, round6(ratio), true
	}
	if kind != market.Stock {
		if whole := math.Round(ratio); whole >= 2 && near(base, close/whole) {
			return "SPLIT", stateApplied, 1, whole, true
		}
		if whole := math.Round(1 / ratio); whole >= 2 && near(base, close*whole) {
			return "SPLIT", stateApplied, whole, 1, true
		}
		if math.Abs(ratio-1) < 0.1 {
			return "", "", 0, 0, false
		}
		return unknown()
	}
	if shares != nil && math.Abs(*shares-1) >= 0.1 {
		if !near(base, close / *shares) {
			return unknown()
		}
		from, to = fraction(*shares)
		return "SPLIT", stateApplied, from, to, true
	}
	if ratio < 1 {
		return unknown()
	}
	return "RIGHTS", stateApplied, 1, round6(ratio), true
}

// near는 기준가를 호가 단위로 맞추면서 생기는 차이를 허용한다.
func near(base, expected float64) bool {
	return math.Abs(base-expected) <= max(1, expected*0.01)
}

// fraction은 1.5를 2주가 3주로 바뀐 것처럼 작은 정수로 적는다. 단주 처리로 생기는 작은 차이는 버린다.
func fraction(ratio float64) (from, to float64) {
	for from := 1.0; from <= 20; from++ {
		to := math.Round(ratio * from)
		if to >= 1 && math.Abs(to/from-ratio) < ratio*0.0005 {
			return from, to
		}
	}
	if ratio < 1 {
		// 10주가 1주가 되는 병합은 단주 때문에 정확히 나뉘지 않는다.
		if from := math.Round(1 / ratio); math.Abs(1/from-ratio) < ratio*0.0005 {
			return from, 1
		}
	}
	return 1, round6(ratio)
}

func round6(value float64) float64 { return math.Round(value*1e6) / 1e6 }

// RefreshSummary는 최근 20거래일 평균 거래대금을 다시 센다.
func (s *Store) RefreshSummary(ctx context.Context, calendar string) error {
	_, err := s.DB.Exec(ctx, `
		WITH recent AS (
		    SELECT min(date) AS start FROM (
		        SELECT date FROM market_days WHERE calendar = $1 AND state = 'OPEN' ORDER BY date DESC LIMIT 20
		    ) days
		)
		UPDATE instruments i SET average_trading_value = (
		    SELECT avg(trading_value) FROM raw_prices r, recent
		    WHERE r.instrument_id = i.id AND r.date >= recent.start)
		WHERE i.calendar = $1 AND i.kind <> 'INDEX' AND i.listed`, calendar)
	return err
}
