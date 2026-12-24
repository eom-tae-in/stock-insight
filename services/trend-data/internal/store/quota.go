package store

import (
	"context"
	"errors"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/jackc/pgx/v5"
)

// Receipt는 쓴 것으로 적은 요청 하나다.
type Receipt struct {
	provider, pool string
	periodEndsOn   time.Time
}

type budget struct {
	period    quota.Period
	remaining *int
	used      map[string]int
}

// readBudget은 이번 기간에 쓴 수를 읽는다. SerpApi의 기간을 아직 모르면 nil이다.
func readBudget(ctx context.Context, tx pgx.Tx, provider string, now time.Time) (*budget, error) {
	b := &budget{period: quota.Month(now), used: map[string]int{}}
	if provider == interest.Google {
		var endsOn time.Time
		err := tx.QueryRow(ctx,
			"SELECT period_ends_on, remaining FROM provider_accounts WHERE provider = $1", provider).Scan(&endsOn, &b.remaining)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		b.period = quota.Period{StartsOn: endsOn.AddDate(0, -1, 0), EndsOn: endsOn}
	}
	rows, err := tx.Query(ctx,
		"SELECT pool, used FROM provider_usage WHERE provider = $1 AND period_ends_on = $2", provider, b.period.EndsOn)
	if err != nil {
		return nil, err
	}
	var pool string
	var used int
	_, err = pgx.ForEachRow(rows, []any{&pool, &used}, func() error {
		b.used[pool] = used
		return nil
	})
	return b, err
}

func (s *Store) allows(b *budget, provider, pool string, now time.Time) bool {
	return s.Plans[provider].Allows(pool, b.used, b.period, interest.DateIn(now, interest.Seoul), b.remaining)
}

// allowed는 지금 불러도 되는 쓰임새다. 기간을 모르면 부르기 전에 확인하므로 모두 된다고 본다.
func (s *Store) allowed(ctx context.Context, tx pgx.Tx, provider string, now time.Time) ([]string, error) {
	b, err := readBudget(ctx, tx, provider, now)
	if err != nil {
		return nil, err
	}
	pools := []string{}
	for _, pool := range quota.Pools {
		if b == nil || s.allows(b, provider, pool, now) {
			pools = append(pools, pool)
		}
	}
	return pools, nil
}

// settle은 처음 받을 것들을 한도에 따라 "수집 대기"와 "한도 대기"로 나눈다.
func settle(ctx context.Context, tx pgx.Tx, provider string, allowed []string) error {
	_, err := tx.Exec(ctx, `
		UPDATE series SET state = CASE WHEN pool = ANY($2) THEN 'QUEUED' ELSE 'WAITING_QUOTA' END
		WHERE provider = $1 AND (state = 'QUEUED' AND NOT pool = ANY($2) OR state = 'WAITING_QUOTA' AND pool = ANY($2))`,
		provider, allowed)
	return err
}

// Settle은 지금 불러도 되는 쓰임새를 주고 기다리는 시계열의 상태를 맞춘다.
func (s *Store) Settle(ctx context.Context, provider string, now time.Time) (allowed []string, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		if allowed, err = s.allowed(ctx, tx, provider, now); err != nil {
			return err
		}
		return settle(ctx, tx, provider, allowed)
	})
	return allowed, err
}

// Reserve는 공급원을 부르기 전에 한 건을 썼다고 적는다. 한도가 없으면 nil이다.
// 부른 뒤에 적으면 그 사이에 멈췄을 때 쓴 것을 잊는다.
func (s *Store) Reserve(ctx context.Context, provider, pool string, now time.Time) (receipt *Receipt, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		// 두 대가 함께 떠도 마지막 한 건을 나눠 쓰지 않게 한 번에 하나씩 확인한다.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "quota "+provider); err != nil {
			return err
		}
		b, err := readBudget(ctx, tx, provider, now)
		if err != nil || b == nil || !s.allows(b, provider, pool, now) {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO provider_usage AS u (provider, period_ends_on, pool, used) VALUES ($1, $2, $3, 1)
			ON CONFLICT (provider, period_ends_on, pool) DO UPDATE SET used = u.used + 1`,
			provider, b.period.EndsOn, pool); err != nil {
			return err
		}
		receipt = &Receipt{provider, pool, b.period.EndsOn}
		_, err = tx.Exec(ctx, "UPDATE provider_accounts SET remaining = remaining - 1 WHERE provider = $1", provider)
		return err
	})
	return receipt, err
}

// Refund는 공급원이 세지 않은 요청을 되돌린다.
func (s *Store) Refund(ctx context.Context, receipt *Receipt) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE provider_usage SET used = used - 1
			WHERE provider = $1 AND period_ends_on = $2 AND pool = $3 AND used > 0`,
			receipt.provider, receipt.periodEndsOn, receipt.pool); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			"UPDATE provider_accounts SET remaining = remaining + 1 WHERE provider = $1 AND period_ends_on = $2",
			receipt.provider, receipt.periodEndsOn)
		return err
	})
}

// AccountCheckedAt은 SerpApi의 남은 수를 마지막으로 확인한 때다.
func (s *Store) AccountCheckedAt(ctx context.Context, provider string) (at time.Time, err error) {
	err = s.DB.QueryRow(ctx,
		"SELECT coalesce(max(checked_at), 'epoch') FROM provider_accounts WHERE provider = $1", provider).Scan(&at)
	return at, err
}

// SaveAccount는 공급원이 알려 준 남은 수를 적는다. 우리 장부와 다르면 둘 중 적게 남은 쪽을 따르게 된다.
func (s *Store) SaveAccount(ctx context.Context, provider string, remaining int, renewsOn, now time.Time) error {
	_, err := s.DB.Exec(ctx, `
		INSERT INTO provider_accounts (provider, period_ends_on, remaining, checked_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (provider) DO UPDATE
		SET period_ends_on = excluded.period_ends_on, remaining = excluded.remaining, checked_at = excluded.checked_at`,
		provider, renewsOn, remaining, now)
	return err
}

// Exhaust는 공급원이 한도를 다 썼다고 한 것을 적는다.
func (s *Store) Exhaust(ctx context.Context, provider string) error {
	_, err := s.DB.Exec(ctx, "UPDATE provider_accounts SET remaining = 0 WHERE provider = $1", provider)
	return err
}

// Published는 네이버가 값을 낸 날의 범위와 그 사이에 빠뜨린 날이다.
type Published struct {
	First, Last time.Time
	Holes       []time.Time
	CheckedAt   time.Time
}

// PublishedDays는 확인한 적이 없으면 nil이다.
func (s *Store) PublishedDays(ctx context.Context, provider string) (*Published, error) {
	var p Published
	err := s.DB.QueryRow(ctx,
		"SELECT first_day, last_day, holes, checked_at FROM published_days WHERE provider = $1", provider,
	).Scan(&p.First, &p.Last, &p.Holes, &p.CheckedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// SavePublishedDays는 확인한 날을 바꾼다.
func (s *Store) SavePublishedDays(ctx context.Context, provider string, p *Published) error {
	_, err := s.DB.Exec(ctx, `
		INSERT INTO published_days (provider, first_day, last_day, holes, checked_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (provider) DO UPDATE
		SET first_day = excluded.first_day, last_day = excluded.last_day, holes = excluded.holes, checked_at = excluded.checked_at`,
		provider, p.First, p.Last, p.Holes, p.CheckedAt)
	return err
}

// 이만큼 이어서 실패하면 공급원이 멈춘 것으로 본다.
const failuresToRest = 3

// NoteFailure는 공급원의 실패를 적는다. 세 번 이어지거나 rest가 true면 쉬고, 계속되면 더 오래 쉰다. 쉬면 끝나는 때를 준다.
func (s *Store) NoteFailure(ctx context.Context, provider string, rest bool, now time.Time, waits []time.Duration) (until *time.Time, err error) {
	err = s.inTx(ctx, func(tx pgx.Tx) error {
		var failures int
		if err := tx.QueryRow(ctx, `
			INSERT INTO provider_blocks AS b (provider, failures, blocked_until)
			VALUES ($1, CASE WHEN $2 THEN $3 ELSE 1 END, 'epoch')
			ON CONFLICT (provider) DO UPDATE
			SET failures = CASE WHEN $2 THEN greatest(b.failures + 1, $3) ELSE b.failures + 1 END
			RETURNING failures`, provider, rest, failuresToRest).Scan(&failures); err != nil || failures < failuresToRest {
			return err
		}
		end := now.Add(waits[min(failures-failuresToRest, len(waits)-1)])
		until = &end
		_, err := tx.Exec(ctx, "UPDATE provider_blocks SET blocked_until = $2 WHERE provider = $1", provider, end)
		return err
	})
	return until, err
}

// NoteSuccess는 공급원이 다시 응답했다고 적는다.
func (s *Store) NoteSuccess(ctx context.Context, provider string) error {
	_, err := s.DB.Exec(ctx, "DELETE FROM provider_blocks WHERE provider = $1", provider)
	return err
}

// BlockedUntil은 쉬는 중이면 끝나는 때, 아니면 지난 시각이다.
func (s *Store) BlockedUntil(ctx context.Context, provider string) (until time.Time, err error) {
	err = s.DB.QueryRow(ctx,
		"SELECT coalesce(max(blocked_until), 'epoch') FROM provider_blocks WHERE provider = $1", provider).Scan(&until)
	return until, err
}
