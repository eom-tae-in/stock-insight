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

// Event는 보낼 이벤트다. JSON 모양은 contracts/trend-data/events/에 있다.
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
