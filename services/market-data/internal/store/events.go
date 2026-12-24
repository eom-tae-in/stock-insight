package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// 보낸 이벤트, 처리한 이벤트, 비활성 구독을 남겨 두는 기간(ADR-0005, ADR-0006).
const (
	keepSent     = 7 * 24 * time.Hour
	keepReceived = 30 * 24 * time.Hour
	keepInactive = 30 * 24 * time.Hour
)

// Event는 보낼 이벤트다. JSON 모양은 contracts/market-data/events/에 있다.
type Event struct {
	Seq        int64           `json:"-"`
	ID         string          `json:"event_id"`
	Type       string          `json:"type"`
	Version    int             `json:"version"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}

// SendEvents는 아직 보내지 않은 이벤트를 limit개까지 send에 주고, 성공하면 보냈다고 적는다.
// 보낸 뒤 적기 전에 멈추면 같은 이벤트를 다시 보낸다. 여러 대가 불러도 같은 것을 함께 집지 않는다.
func (s *Store) SendEvents(ctx context.Context, limit int, now time.Time, send func([]Event) error) (sent int, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT seq, event_id::text, type, 1, occurred_at, data FROM outbox
			WHERE published_at IS NULL ORDER BY seq LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
		if err != nil {
			return err
		}
		events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
		if err != nil || len(events) == 0 {
			return err
		}
		if err := send(events); err != nil {
			return err
		}
		numbers := make([]int64, len(events))
		for i, event := range events {
			numbers[i] = event.Seq
		}
		sent = len(events)
		_, err = tx.Exec(ctx, "UPDATE outbox SET published_at = $2 WHERE seq = ANY($1)", numbers, now)
		return err
	})
	return sent, err
}

// announceSplits는 이 트랜잭션에서 바뀐 분할을 알린다. 판을 올린 뒤에 부른다.
// 사람이 확인하지 않은 것은 가격에 반영하지 않았으므로 알리지 않는다.
func announceSplits(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		WITH changed AS (
		    UPDATE splits SET unannounced = false,
		        announced_state = CASE WHEN state = 'APPLIED' THEN 'APPLIED'
		                               WHEN announced_state = 'APPLIED' THEN 'CANCELLED'
		                               ELSE announced_state END
		    WHERE unannounced
		    RETURNING new.*, old.announced_state AS before
		)
		INSERT INTO outbox (type, data)
		SELECT 'split.detected', jsonb_build_object(
		    'split_id', c.id, 'series_key', i.series_key, 'date', c.date,
		    'from', c.from_quantity, 'to', c.to_quantity, 'state', c.announced_state, 'revision', m.revision)
		FROM changed c
		JOIN instruments i ON i.id = c.instrument_id
		JOIN market_revisions m ON m.market = CASE WHEN i.kind = 'INDEX' THEN 'INDEX' ELSE i.calendar END
		WHERE c.announced_state = 'APPLIED' OR c.before = 'APPLIED'
		ORDER BY c.date, i.id`)
	return err
}

// AnnouncePrices는 지난번에 알린 뒤 그 시장의 가격이 바뀌었으면 한 번 알린다.
// 판과 비교하므로 수집 도중에 멈췄어도 다음 수집 뒤에 빠짐없이 알린다.
func (s *Store) AnnouncePrices(ctx context.Context, name string) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var revision, announced int64
		if err := tx.QueryRow(ctx,
			"SELECT revision, announced_revision FROM market_revisions WHERE market = $1 FOR UPDATE", name,
		).Scan(&revision, &announced); err != nil || revision == announced {
			return err
		}
		keys := []string{}
		var through *time.Time
		var err error
		switch name {
		case marketKR:
			err = tx.QueryRow(ctx,
				"SELECT max(date) FROM market_days WHERE calendar = 'KR' AND state = 'OPEN'").Scan(&through)
		case marketIndex:
			err = tx.QueryRow(ctx, `
				SELECT max(p.date) FROM instruments i JOIN prices p ON p.instrument_id = i.id
				WHERE i.kind = 'INDEX'`).Scan(&through)
		default:
			err = tx.QueryRow(ctx, `
				SELECT coalesce(array_agg(i.series_key ORDER BY i.id), '{}'), max(last.date)
				FROM collections c JOIN instruments i ON i.id = c.instrument_id
				CROSS JOIN LATERAL (SELECT max(date) AS date FROM prices p WHERE p.instrument_id = i.id) last
				WHERE i.kind <> 'INDEX' AND c.changed_revision > $1`, announced).Scan(&keys, &through)
		}
		if err != nil {
			return err
		}
		if through != nil {
			data, err := json.Marshal(map[string]any{
				"market": name, "all_series": name != marketUS, "series_keys": keys,
				"data_through": through.Format(time.DateOnly), "revision": revision,
			})
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, "INSERT INTO outbox (type, data) VALUES ('prices.updated', $1)", data); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "UPDATE market_revisions SET announced_revision = revision WHERE market = $1", name)
		return err
	})
}

// receive는 처음 받은 이벤트만 apply로 처리한다.
func (s *Store) receive(ctx context.Context, eventID string, now time.Time, apply func(pgx.Tx) error) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			"INSERT INTO inbox (event_id, received_at) VALUES ($1, $2) ON CONFLICT DO NOTHING", eventID, now)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return apply(tx)
	})
}

// CleanEvents는 보관 기간이 지난 기록을 지운다.
func (s *Store) CleanEvents(ctx context.Context, now time.Time) error {
	_, sent := s.DB.Exec(ctx, "DELETE FROM outbox WHERE published_at < $1", now.Add(-keepSent))
	_, received := s.DB.Exec(ctx, "DELETE FROM inbox WHERE received_at < $1", now.Add(-keepReceived))
	_, inactive := s.DB.Exec(ctx,
		"DELETE FROM subscriptions WHERE NOT active AND changed_at < $1", now.Add(-keepInactive))
	return errors.Join(sent, received, inactive)
}
