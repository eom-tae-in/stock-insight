// Package collect는 한도 안에서 공급원의 관심도를 받아 저장한다.
package collect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/naver"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/serpapi"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// 늘 검색되는 말. 이 말의 값이 있는 날은 네이버가 데이터를 낸 날이다.
	yardstick = "날씨"
	// 어제 값이 아직 없을 때 다시 확인하는 간격
	publishedInterval = time.Hour
	// SerpApi의 남은 수를 다시 묻는 간격. 그 사이에는 우리가 쓴 만큼 뺀다.
	accountInterval = 10 * time.Minute
	// Google은 끝난 주를 며칠 뒤에 확정한다.
	googleLagDays = 3
	// 이만큼 이어서 실패하면 처음 받는 것을 멈추고 실패로 알린다.
	maxAttempts = 4
	// 데이터가 없다고 한 검색어를 다시 묻지 않는 기간
	noDataWait = 30 * 24 * time.Hour
)

// 공급원이 멈췄을 때 쉬는 시간. 계속 멈춰 있으면 6시간에 한 번만 불러 본다.
var restWaits = []time.Duration{5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour}

// Collector는 공급원과 저장소를 잇는다. nil인 공급원은 받지 않는다.
type Collector struct {
	Store  *store.Store
	Naver  *naver.Client
	Google *serpapi.Client
	// Reconcile은 하루 한 번 구독 기록을 원본과 맞춘다. nil이면 하지 않는다.
	Reconcile func(context.Context) error
	Now       func() time.Time
	// 공급원을 부르는 간격
	NaverInterval, GoogleInterval time.Duration

	wakeNaver, wakeGoogle chan struct{}
	lastNaver, lastGoogle time.Time // 마지막으로 부른 때
}

// New는 실제 시계를 쓰는 Collector를 만든다. 네이버는 초당 50건, SerpApi 무료는 시간당 50건까지다.
func New(s *store.Store) *Collector {
	return &Collector{
		Store: s, Now: time.Now, NaverInterval: 100 * time.Millisecond, GoogleInterval: 90 * time.Second,
		wakeNaver: make(chan struct{}, 1), wakeGoogle: make(chan struct{}, 1),
	}
}

// Wake는 새로 부탁받은 수집을 바로 시작하게 한다.
func (c *Collector) Wake() {
	for _, wake := range []chan struct{}{c.wakeNaver, c.wakeGoogle} {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

// 새 버전을 배포하는 동안 두 대가 떠도 한 대만 공급원을 부르게 하는 잠금의 번호.
const lockID = 720_316

// Run은 ctx가 끝날 때까지 수집한다.
func (c *Collector) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := c.runLocked(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("collector restarts", "error", err)
		}
		sleep(ctx, 10*time.Second, nil)
	}
}

func (c *Collector) runLocked(ctx context.Context) error {
	conn, err := c.Store.DB.Acquire(ctx)
	if err != nil {
		return err
	}
	// 잠금은 이 연결에 붙어 있으므로 풀에 돌려주지 않고 닫는다.
	defer func() { _ = conn.Hijack().Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", lockID); err != nil {
		return err
	}
	slog.Info("collector started", "naver", c.Naver != nil, "google", c.Google != nil)

	ctx, cancel := context.WithCancel(ctx)
	var loops sync.WaitGroup
	defer loops.Wait()
	defer cancel()
	if c.Naver != nil {
		loops.Go(func() { every(ctx, time.Minute, c.wakeNaver, "naver", c.CollectNaver) })
	}
	if c.Google != nil {
		loops.Go(func() { every(ctx, time.Minute, c.wakeGoogle, "google", c.CollectGoogle) })
	}
	loops.Go(func() { every(ctx, 24*time.Hour, nil, "clean", c.Clean) })
	if c.Reconcile != nil {
		loops.Go(func() { every(ctx, 24*time.Hour, nil, "subscriptions", c.Reconcile) })
	}
	return keepLock(ctx, conn)
}

// Clean은 오래된 이벤트 기록과 쓰지 않는 시계열의 데이터를 지운다.
func (c *Collector) Clean(ctx context.Context) error {
	deleted, err := c.Store.DeleteUnused(ctx, c.Now())
	if deleted > 0 {
		slog.Info("unused series deleted", "count", deleted)
	}
	return errors.Join(err, c.Store.CleanEvents(ctx, c.Now()))
}

// keepLock은 잠금을 쥔 연결이 끊기면 돌아온다.
func keepLock(ctx context.Context, conn *pgxpool.Conn) error {
	for {
		sleep(ctx, 30*time.Second, nil)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := conn.Ping(ctx); err != nil {
			return err
		}
	}
}

// every는 바로 한 번 하고 간격마다 되풀이한다. 실패하면 10분 안에 다시 한다.
func every(ctx context.Context, interval time.Duration, wake <-chan struct{}, name string, job func(context.Context) error) {
	for ctx.Err() == nil {
		wait := interval
		if err := job(ctx); err != nil && ctx.Err() == nil {
			slog.Error("collection failed", "job", name, "error", err)
			wait = min(interval, 10*time.Minute)
		}
		sleep(ctx, wait, wake)
	}
}

func sleep(ctx context.Context, wait time.Duration, wake <-chan struct{}) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	case <-wake:
	}
}

// CollectNaver는 네이버에서 지금 받을 것을 모두 받는다.
func (c *Collector) CollectNaver(ctx context.Context) error {
	var published *store.Published
	ready := func() (time.Time, bool, error) {
		var err error
		if published, err = c.published(ctx); err != nil || published == nil {
			return time.Time{}, false, err
		}
		return published.Last, true, nil
	}
	fetch := func(key interest.Key) (*interest.Series, error) {
		wait(ctx, &c.lastNaver, c.NaverInterval)
		start := published.Last.AddDate(-5, 0, 1)
		values, err := c.Naver.Fetch(ctx, key, start, published.Last)
		if err != nil {
			return nil, err
		}
		return fill(values, start, published), nil
	}
	return c.collect(ctx, interest.Naver, ready, fetch)
}

// CollectGoogle은 SerpApi에서 지금 받을 것을 모두 받는다.
func (c *Collector) CollectGoogle(ctx context.Context) error {
	ready := func() (time.Time, bool, error) {
		latest := LatestGoogleDay(c.Now())
		// 받을 것이 있을 때만 남은 수를 묻는다.
		task, err := c.Store.NextTask(ctx, interest.Google, quota.Pools, latest, c.Now())
		if err != nil || task == nil {
			return latest, false, err
		}
		known, err := c.syncAccount(ctx)
		return latest, known, err
	}
	fetch := func(key interest.Key) (*interest.Series, error) {
		wait(ctx, &c.lastGoogle, c.GoogleInterval)
		return c.Google.Fetch(ctx, key)
	}
	return c.collect(ctx, interest.Google, ready, fetch)
}

// wait은 지난번에 부른 때부터 interval이 지나게 한다. 깨워서 바로 돌아도 간격을 지킨다.
func wait(ctx context.Context, last *time.Time, interval time.Duration) {
	sleep(ctx, time.Until(last.Add(interval)), nil)
	*last = time.Now()
}

// LatestGoogleDay는 값이 확정됐을 마지막 토요일이다.
func LatestGoogleDay(now time.Time) time.Time {
	day := interest.DateIn(now, time.UTC).AddDate(0, 0, -googleLagDays)
	return day.AddDate(0, 0, -(int(day.Weekday())+1)%7)
}

// collect는 줄에 있는 시계열을 하나씩 받는다. 줄이 비거나, 한도를 다 쓰거나, 공급원이 멈추면 돌아온다.
func (c *Collector) collect(
	ctx context.Context, provider string,
	ready func() (latest time.Time, ok bool, err error), fetch func(interest.Key) (*interest.Series, error),
) error {
	for ctx.Err() == nil {
		until, err := c.Store.BlockedUntil(ctx, provider)
		if err != nil || c.Now().Before(until) {
			return err
		}
		if work, err := c.Store.HasWork(ctx, provider); err != nil || !work {
			return err
		}
		latest, ok, err := ready()
		if err != nil {
			return err
		}
		allowed, err := c.Store.Settle(ctx, provider, c.Now())
		if err != nil || !ok {
			return err
		}
		task, err := c.Store.NextTask(ctx, provider, allowed, latest, c.Now())
		if err != nil || task == nil {
			return err
		}
		if err := c.collectOne(ctx, provider, task, latest, fetch); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (c *Collector) collectOne(
	ctx context.Context, provider string, task *store.Task, latest time.Time,
	fetch func(interest.Key) (*interest.Series, error),
) error {
	key, err := interest.Parse(task.SeriesKey)
	if err != nil {
		return err
	}
	receipt, err := c.Store.Reserve(ctx, provider, task.Pool, c.Now())
	if err != nil || receipt == nil {
		return err
	}
	if err := c.Store.MarkCollecting(ctx, task); err != nil {
		return err
	}
	series, err := fetch(key)
	now := c.Now()
	if err == nil {
		err = plausible(task, series)
	}
	if err == nil {
		next := now
		if series.End().Before(latest) {
			next = now.Add(24 * time.Hour) // 아직 마지막 주가 확정되지 않았다. 바로 다시 받으면 한도만 쓴다
		}
		err = c.Store.Save(ctx, task, series, now, next)
	}
	if err == nil {
		slog.Info("series saved", "series", task.SeriesKey, "through", series.End().Format(time.DateOnly))
		return c.Store.NoteSuccess(ctx, provider)
	}
	return c.fail(ctx, provider, task, receipt, err)
}

// fail은 실패한 까닭에 따라 시계열이나 공급원을 쉬게 한다. 어느 쪽이든 전에 받은 판은 그대로다.
func (c *Collector) fail(ctx context.Context, provider string, task *store.Task, receipt *store.Receipt, reason error) error {
	now := c.Now()
	if ctx.Err() != nil {
		return c.Store.Requeue(context.WithoutCancel(ctx), task) // 끄는 중이다. 보낸 요청은 쓴 것으로 둔다
	}
	if errors.Is(reason, interest.ErrNotCounted) {
		if err := c.Store.Refund(ctx, receipt); err != nil {
			return err
		}
	}
	switch {
	case errors.Is(reason, interest.ErrExhausted):
		slog.Warn("provider quota is used up", "provider", provider)
		return errors.Join(c.Store.Requeue(ctx, task), c.Store.Exhaust(ctx, provider))
	case errors.Is(reason, interest.ErrBlocked):
		_, err := c.noteFailure(ctx, provider, reason)
		return errors.Join(err, c.Store.Requeue(ctx, task))
	case errors.Is(reason, interest.ErrNoData), errors.Is(reason, interest.ErrInvalid):
		slog.Warn("series is refused", "series", task.SeriesKey, "error", reason)
		wait := noDataWait
		if errors.Is(reason, interest.ErrInvalid) {
			wait = 24 * time.Hour
		}
		return errors.Join(c.Store.Fail(ctx, task, reason, now, now.Add(wait), true), c.Store.NoteSuccess(ctx, provider))
	}
	// 저장이 실패한 것도 여기로 온다. 바로 다시 받으면 한도만 쓰므로 똑같이 쉰다.
	resting, err := c.noteFailure(ctx, provider, reason)
	// 공급원이 멈춘 동안의 실패로 시계열을 포기하지 않는다.
	giveUp := !resting && task.Attempts+1 >= maxAttempts
	next := now.Add(retryAfter(task.Attempts))
	if giveUp && !task.IsRefresh() {
		next = now // 사용자가 다시 부탁하면 바로 받는다
	}
	slog.Warn("series failed", "series", task.SeriesKey, "attempts", task.Attempts+1, "error", reason)
	return errors.Join(err, c.Store.Fail(ctx, task, reason, now, next, giveUp))
}

func (c *Collector) noteFailure(ctx context.Context, provider string, reason error) (resting bool, err error) {
	until, err := c.Store.NoteFailure(ctx, provider, errors.Is(reason, interest.ErrBlocked), c.Now(), restWaits)
	if until != nil {
		slog.Error("provider rests", "provider", provider, "until", until, "error", reason)
	}
	return until != nil, err
}

// plausible은 새로 받은 것이 가진 것을 바꿔도 될 만한지 본다.
func plausible(task *store.Task, series *interest.Series) error {
	if !task.Searched {
		return nil
	}
	for _, value := range series.Values {
		if value != nil && *value > 0 {
			return nil
		}
	}
	return errors.New("검색되던 말의 값이 모두 0으로 왔다")
}

// published는 네이버가 어느 날까지 냈는지다. 어제 값이 아직 없으면 한 시간마다 다시 확인한다.
// 처음인데 확인하지 못하면 nil이다.
func (c *Collector) published(ctx context.Context) (*store.Published, error) {
	now := c.Now()
	yesterday := interest.DateIn(now, interest.Seoul).AddDate(0, 0, -1)
	have, err := c.Store.PublishedDays(ctx, interest.Naver)
	if err != nil {
		return nil, err
	}
	if have != nil && (!have.Last.Before(yesterday) || now.Before(have.CheckedAt.Add(publishedInterval))) {
		return have, nil
	}
	receipt, err := c.Store.Reserve(ctx, interest.Naver, quota.Check, now)
	if err != nil || receipt == nil {
		return have, err
	}
	key, err := interest.NewNaver(yardstick, "all", "all", nil)
	if err != nil {
		return nil, err
	}
	// 어제까지 나오지 않았어도 5년을 채우게 조금 더 앞에서 시작한다.
	first := yesterday.AddDate(-5, -1, 0)
	values, err := c.Naver.Fetch(ctx, key, first, yesterday)
	if err == nil && have != nil && len(values) > 0 && lastDay(values).Before(have.Last) {
		err = store.ErrOlder
	}
	days := int(yesterday.Sub(first)/(24*time.Hour)) + 1
	if err == nil && len(values) < days*9/10 {
		err = fmt.Errorf("기준 검색어의 값이 %d일 가운데 %d일뿐이다", days, len(values))
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, noteErr := c.noteFailure(ctx, interest.Naver, err); noteErr != nil {
			return nil, noteErr
		}
		return nil, fmt.Errorf("네이버가 낸 날을 확인하지 못했다: %w", err)
	}
	found := &store.Published{First: first, Last: lastDay(values), Holes: []time.Time{}, CheckedAt: now}
	for date := first; date.Before(found.Last); date = date.AddDate(0, 0, 1) {
		if _, ok := values[date]; !ok {
			found.Holes = append(found.Holes, date)
		}
	}
	return found, errors.Join(c.Store.SavePublishedDays(ctx, interest.Naver, found), c.Store.NoteSuccess(ctx, interest.Naver))
}

func lastDay(values map[time.Time]float64) (last time.Time) {
	for date := range values {
		if date.After(last) {
			last = date
		}
	}
	return last
}

// fill은 응답에 없는 날을 채운다. 네이버는 검색이 없던 날을 빼고 주므로 0이고,
// 기준 검색어에도 없는 날은 네이버가 빠뜨린 날이므로 값이 없는 것이다.
func fill(values map[time.Time]float64, start time.Time, published *store.Published) *interest.Series {
	holes := map[time.Time]bool{}
	for _, date := range published.Holes {
		holes[date] = true
	}
	series := &interest.Series{Start: start, Step: 1}
	for date := start; !date.After(published.Last); date = date.AddDate(0, 0, 1) {
		value, ok := values[date]
		if !ok && holes[date] {
			series.Values = append(series.Values, nil)
			continue
		}
		series.Values = append(series.Values, &value)
	}
	return series
}

// syncAccount는 SerpApi의 남은 수를 맞춘다. 확인하지 못하면 부르지 않는다.
func (c *Collector) syncAccount(ctx context.Context) (known bool, err error) {
	now := c.Now()
	checkedAt, err := c.Store.AccountCheckedAt(ctx, interest.Google)
	if err != nil || now.Before(checkedAt.Add(accountInterval)) {
		return err == nil, err
	}
	account, err := c.Google.Account(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		_, noteErr := c.noteFailure(ctx, interest.Google, err)
		return false, errors.Join(fmt.Errorf("SerpApi의 남은 수를 확인하지 못했다: %w", err), noteErr)
	}
	return true, c.Store.SaveAccount(ctx, interest.Google, account.Remaining, account.RenewsOn, now)
}

// retryAfter는 1분, 5분, 25분, 그 뒤로 2시간이다.
func retryAfter(attempts int) time.Duration {
	wait := time.Minute
	for range min(attempts, 3) {
		wait *= 5
	}
	return min(wait, 2*time.Hour)
}

// Status는 관리자 화면에 보여 줄 공급원의 상태다.
type Status struct {
	Source       string
	State        string
	DataThrough  *time.Time
	BlockedUntil *time.Time
	Count        int
	Failed       int
	Budget       store.Budget
}

const (
	StateOff     = "OFF" // 설정하지 않아 부르지 않는다
	StateBlocked = "BLOCKED"
	StateLate    = "LATE" // 와야 할 날의 값이 하루 넘게 오지 않았다
	StateOK      = "OK"
)

// Statuses는 네이버와 Google의 상태다.
func (c *Collector) Statuses(ctx context.Context) ([]Status, error) {
	now := c.Now()
	dayAgo := now.AddDate(0, 0, -1)
	sources := []struct {
		name   string
		on     bool
		latest time.Time // 하루 전에 이미 받을 수 있던 마지막 날
	}{
		{interest.Naver, c.Naver != nil, interest.DateIn(dayAgo, interest.Seoul).AddDate(0, 0, -1)},
		{interest.Google, c.Google != nil, LatestGoogleDay(dayAgo)},
	}
	statuses := []Status{}
	for _, source := range sources {
		total, err := c.Store.Totals(ctx, source.name, now)
		if err != nil {
			return nil, err
		}
		budget, err := c.Store.Budget(ctx, source.name, now)
		if err != nil {
			return nil, err
		}
		until, err := c.Store.BlockedUntil(ctx, source.name)
		if err != nil {
			return nil, err
		}
		status := Status{
			Source: source.name, State: StateOK, DataThrough: total.Through, Count: total.Count, Failed: total.Failed, Budget: budget,
		}
		switch {
		case !source.on:
			status.State = StateOff
		case now.Before(until):
			status.State, status.BlockedUntil = StateBlocked, &until
		case total.Overdue != nil && !total.Overdue.After(source.latest):
			status.State = StateLate
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// Recollect는 관리자가 누른 다시 받기다. keys가 비어 있으면 그 공급원의 실패를 모두 다시 받고 쉬는 것도 끝낸다.
func (c *Collector) Recollect(ctx context.Context, provider string, keys []string) (requeued int, err error) {
	if len(keys) == 0 {
		if err := c.Store.NoteSuccess(ctx, provider); err != nil {
			return 0, err
		}
	}
	if requeued, err = c.Store.Retry(ctx, provider, keys, c.Now()); err != nil {
		return 0, err
	}
	c.Wake()
	return requeued, nil
}
