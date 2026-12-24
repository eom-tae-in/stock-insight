// Package store는 market-data의 PostgreSQL을 읽고 쓴다.
package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store는 DB 연결을 가진다.
type Store struct{ DB *pgxpool.Pool }

// 화면용 가격의 판은 시장마다 따로 센다.
const (
	marketKR    = "KR"
	marketUS    = "US"
	marketIndex = "INDEX"
)

// inTx는 fn이 성공했을 때만 저장한다.
func (s *Store) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.DB, fn)
}

// bump는 그 시장의 판을 올린다. 같은 시장을 고치는 다른 저장은 여기서 기다린다.
func bump(ctx context.Context, tx pgx.Tx, name string) (revision int64, err error) {
	err = tx.QueryRow(ctx,
		"UPDATE market_revisions SET revision = revision + 1 WHERE market = $1 RETURNING revision", name).Scan(&revision)
	return revision, err
}

// bumpSeries는 판을 올리고, 종목마다 따로 받는 시계열이면 바뀐 판을 적는다.
func bumpSeries(ctx context.Context, tx pgx.Tx, name string, instrumentID int) error {
	revision, err := bump(ctx, tx, name)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx,
		"UPDATE collections SET changed_revision = $2 WHERE instrument_id = $1", instrumentID, revision)
	return err
}

// split은 저장할 분할 기록이다.
type split struct {
	instrumentID int
	market.Split
	kind, source, state string
}

const (
	stateApplied = "APPLIED"
	stateReview  = "REVIEW"
)

// putSplit은 기록이 새로 생기거나 바뀌었으면 true다. 관리자가 정한 것은 고치지 않는다.
func putSplit(ctx context.Context, tx pgx.Tx, s split) (bool, error) {
	tag, err := tx.Exec(ctx, `
		INSERT INTO splits (instrument_id, date, kind, from_quantity, to_quantity, source, state)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (instrument_id, date) DO UPDATE
		SET kind = excluded.kind, from_quantity = excluded.from_quantity, to_quantity = excluded.to_quantity,
		    source = excluded.source, state = excluded.state, updated_at = now(), unannounced = true
		WHERE NOT splits.decided_by_admin
		  AND (splits.kind, splits.from_quantity, splits.to_quantity, splits.source, splits.state)
		      IS DISTINCT FROM
		      (excluded.kind, excluded.from_quantity, excluded.to_quantity, excluded.source, excluded.state)`,
		s.instrumentID, s.Date, s.kind, s.From, s.To, s.source, s.state)
	return tag.RowsAffected() > 0, err
}

// CancelSplit은 잘못 찾은 분할을 취소하고 화면용 가격을 다시 만든다. 다음 수집이 되살리지 않는다.
func (s *Store) CancelSplit(ctx context.Context, seriesKey string, date time.Time) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var id int
		var name string
		err := tx.QueryRow(ctx, `
			UPDATE splits SET state = 'CANCELLED', decided_by_admin = true, updated_at = now(), unannounced = true
			FROM instruments i
			WHERE i.id = instrument_id AND i.series_key = $1 AND date = $2
			RETURNING i.id, CASE WHEN i.kind = 'INDEX' THEN 'INDEX' ELSE i.calendar END`,
			seriesKey, date).Scan(&id, &name)
		if err != nil {
			return fmt.Errorf("%s %s 분할을 찾지 못했다: %w", seriesKey, date.Format(time.DateOnly), err)
		}
		changed, err := rebuild(ctx, tx, id)
		if err != nil {
			return err
		}
		if changed {
			if err := bumpSeries(ctx, tx, name, id); err != nil {
				return err
			}
		}
		return announceSplits(ctx, tx)
	})
}

type displayRow struct {
	Date                           time.Time
	Open, High, Low, Close, Volume float64
}

// adjust는 그날보다 뒤에 있는 분할을 모두 적용한다. 가격은 나누고 거래량은 곱한다.
// 둘 다 날짜순이어야 한다.
func adjust(rows []displayRow, splits []market.Split) []displayRow {
	adjusted := make([]displayRow, len(rows))
	factor, next := 1.0, len(splits)-1
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		for next >= 0 && splits[next].Date.After(row.Date) {
			factor *= splits[next].To / splits[next].From
			next--
		}
		adjusted[i] = displayRow{
			Date:   row.Date,
			Open:   market.Round4(row.Open / factor),
			High:   market.Round4(row.High / factor),
			Low:    market.Round4(row.Low / factor),
			Close:  market.Round4(row.Close / factor),
			Volume: market.Round4(row.Volume * factor),
		}
	}
	return adjusted
}

// rebuild는 한 종목의 화면용 가격을 원본과 분할 기록에서 다시 만든다. 달라진 것이 있으면 true다.
func rebuild(ctx context.Context, tx pgx.Tx, instrumentID int) (bool, error) {
	raw, err := displayRows(ctx, tx, `
		SELECT date, open, high, low, close, volume FROM raw_prices
		WHERE instrument_id = $1 AND open IS NOT NULL ORDER BY date`, instrumentID)
	if err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `
		SELECT date, from_quantity, to_quantity FROM splits
		WHERE instrument_id = $1 AND state = 'APPLIED' ORDER BY date`, instrumentID)
	if err != nil {
		return false, err
	}
	splits, err := pgx.CollectRows(rows, pgx.RowToStructByPos[market.Split])
	if err != nil {
		return false, err
	}
	want := adjust(raw, splits)
	have, err := displayRows(ctx, tx, `
		SELECT date, open, high, low, close, volume FROM prices WHERE instrument_id = $1 ORDER BY date`, instrumentID)
	if err != nil || slices.Equal(have, want) {
		return false, err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM prices WHERE instrument_id = $1", instrumentID); err != nil {
		return false, err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"prices"},
		[]string{"instrument_id", "date", "open", "high", "low", "close", "volume"},
		pgx.CopyFromSlice(len(want), func(i int) ([]any, error) {
			r := want[i]
			return []any{instrumentID, r.Date, r.Open, r.High, r.Low, r.Close, r.Volume}, nil
		}))
	return true, err
}

func displayRows(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]displayRow, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[displayRow])
}
