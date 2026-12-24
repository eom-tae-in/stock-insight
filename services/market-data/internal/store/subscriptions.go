package store

import (
	"context"
	"strings"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/jackc/pgx/v5"
)

// 구독이 없는 시계열을 남겨 두는 날수(ADR-0006).
const keepUnusedDays = 90

// Subscription은 카드 하나가 시계열 하나를 쓰는 것이다.
type Subscription struct {
	ID        string
	SeriesKey string
	Active    bool
	Version   int64
}

// Subscribable은 구독에 따라 갱신을 정하는 시계열인지 본다. 국내와 지수는 늘 받고, 관심도는 다른 서비스의 것이다.
func Subscribable(seriesKey string) bool { return strings.HasPrefix(seriesKey, market.US+"|") }

// ReceiveSubscription은 구독 변경 이벤트를 반영한다.
func (s *Store) ReceiveSubscription(ctx context.Context, eventID string, change Subscription, now time.Time) error {
	return s.receive(ctx, eventID, now, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO subscriptions (subscription_id, series_key, active, version, changed_at)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (subscription_id, series_key) DO UPDATE
			SET active = excluded.active, version = excluded.version, changed_at = excluded.changed_at
			WHERE subscriptions.version < excluded.version`,
			change.ID, change.SeriesKey, change.Active, change.Version, now)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return follow(ctx, tx, change.SeriesKey, now)
	})
}

// follow는 구독이 바뀐 시계열을 마지막으로 쓴 날을 적는다. 구독이 있는데 받은 적이 없거나 실패했으면 줄에 넣는다.
func follow(ctx context.Context, tx pgx.Tx, seriesKey string, now time.Time) error {
	today := market.DateIn(now, market.Seoul)
	if _, err := tx.Exec(ctx, `
		UPDATE collections SET last_used_on = $2
		WHERE instrument_id = (SELECT id FROM instruments WHERE series_key = $1) AND last_used_on < $2`,
		seriesKey, today); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO collections (instrument_id, state, next_attempt_at, last_used_on)
		SELECT id, 'QUEUED', $2, $3 FROM instruments
		WHERE series_key = $1 AND EXISTS (SELECT 1 FROM subscriptions WHERE series_key = $1 AND active)
		ON CONFLICT (instrument_id) DO UPDATE SET state = 'QUEUED', attempts = 0, next_attempt_at = excluded.next_attempt_at
		WHERE collections.state = 'FAILED'`, seriesKey, now, today)
	return err
}

// ReceiveViews는 화면에서 본 날을 적는다.
func (s *Store) ReceiveViews(ctx context.Context, eventID string, keys []string, viewedOn, now time.Time) error {
	return s.receive(ctx, eventID, now, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE collections c SET last_used_on = least($2::date, $3::date)
			FROM instruments i
			WHERE i.id = c.instrument_id AND i.series_key = ANY($1) AND c.last_used_on < least($2::date, $3::date)`,
			keys, viewedOn, market.DateIn(now, market.Seoul))
		return err
	})
}

// ActiveCounts는 시계열별 활성 구독 수다.
func (s *Store) ActiveCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.DB.Query(ctx, "SELECT series_key, count(*) FROM subscriptions WHERE active GROUP BY series_key")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	var key string
	var count int
	_, err = pgx.ForEachRow(rows, []any{&key, &count}, func() error {
		counts[key] = count
		return nil
	})
	return counts, err
}

// ReplaceSubscriptions는 한 시계열의 구독을 원본(analysis)이 asOf에 가진 것과 맞춘다.
// asOf 뒤에 이벤트로 바뀐 것은 원본의 답보다 새것이라 그대로 둔다.
func (s *Store) ReplaceSubscriptions(
	ctx context.Context, seriesKey string, active []Subscription, asOf, now time.Time,
) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		ids := make([]string, len(active))
		for i, sub := range active {
			ids[i] = sub.ID
			if _, err := tx.Exec(ctx, `
				INSERT INTO subscriptions (subscription_id, series_key, active, version, changed_at)
				VALUES ($1, $2, true, $3, $4)
				ON CONFLICT (subscription_id, series_key) DO UPDATE
				SET active = true, version = excluded.version, changed_at = excluded.changed_at
				WHERE subscriptions.version <= excluded.version AND subscriptions.changed_at < $5
				  AND (NOT subscriptions.active OR subscriptions.version < excluded.version)`,
				sub.ID, seriesKey, sub.Version, now, asOf); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE subscriptions SET active = false, changed_at = $4
			WHERE series_key = $1 AND active AND changed_at < $3 AND NOT subscription_id = ANY($2::uuid[])`,
			seriesKey, ids, asOf, now); err != nil {
			return err
		}
		return follow(ctx, tx, seriesKey, now)
	})
}

// DeleteUnused는 구독 없이 90일 동안 쓰지 않은 미국 종목의 데이터를 지우고 몇 개인지 준다.
// 종목 목록에는 남고, 관리자가 정한 분할도 다시 받을 때 쓰려고 남긴다.
func (s *Store) DeleteUnused(ctx context.Context, now time.Time) (deleted int, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			DELETE FROM collections c USING instruments i
			WHERE i.id = c.instrument_id AND i.kind <> 'INDEX' AND c.last_used_on < $1::date - $2::int
			  AND NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.series_key = i.series_key AND s.active)
			RETURNING i.id`, market.DateIn(now, market.Seoul), keepUnusedDays)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			return err
		}
		deleted = len(ids)
		for _, sql := range []string{
			"DELETE FROM raw_prices WHERE instrument_id = ANY($1)",
			"DELETE FROM prices WHERE instrument_id = ANY($1)",
			"DELETE FROM splits WHERE instrument_id = ANY($1) AND NOT decided_by_admin",
			"UPDATE instruments SET average_trading_value = NULL WHERE id = ANY($1)",
		} {
			if _, err := tx.Exec(ctx, sql, ids); err != nil {
				return err
			}
		}
		return nil
	})
	return deleted, err
}
