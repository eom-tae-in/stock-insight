// Package collect는 정해진 때에 공급원에서 가격을 받아 저장한다.
package collect

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/fsc"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/nasdaq"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/yahoo"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ProviderYahoo는 막힘을 적을 때 쓰는 이름이다.
const ProviderYahoo = "YAHOO"

const (
	// 공급원은 기준일 다음 영업일 13시 이후에 반영한다.
	krReadyHour = 13
	// 처음에 받는 미국 가격의 기간. 5년 화면 전체에 YoY가 나온다(ADR-0007).
	usHistoryMonths = 78
	// 이만큼 이어서 실패하면 처음 받는 것을 멈추고 실패로 알린다.
	maxAttempts = 4
)

// Yahoo가 막을 때마다 쉬는 시간. 계속 막히면 일주일에 한 번만 부른다(ADR-0007).
var yahooWaits = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}

// Collector는 공급원과 저장소를 잇는다. nil인 공급원은 받지 않는다.
type Collector struct {
	Store  *store.Store
	FSC    *fsc.Client
	Yahoo  *yahoo.Client
	Nasdaq *nasdaq.Client
	// Reconcile은 하루 한 번 구독 기록을 원본과 맞춘다. nil이면 하지 않는다.
	Reconcile func(context.Context) error
	Now       func() time.Time
	// YahooInterval은 Yahoo를 부르는 간격이다.
	YahooInterval time.Duration

	wakeKR, wakeUS chan struct{}
}

// New는 실제 시계를 쓰는 Collector를 만든다.
func New(s *store.Store) *Collector {
	return &Collector{
		Store: s, Now: time.Now, YahooInterval: 3 * time.Second,
		wakeKR: make(chan struct{}, 1), wakeUS: make(chan struct{}, 1),
	}
}

// Wake는 새로 부탁받은 미국 종목의 수집을 바로 시작하게 한다.
func (c *Collector) Wake() { notify(c.wakeUS) }

// WakeKR은 받지 못한 국내 날짜를 바로 다시 묻게 한다.
func (c *Collector) WakeKR() { notify(c.wakeKR) }

func notify(wake chan struct{}) {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// 새 버전을 배포하는 동안 두 대가 떠도 한 대만 공급원을 부르게 하는 잠금의 번호.
const lockID = 720_315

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
	slog.Info("collector started", "fsc", c.FSC != nil, "yahoo", c.Yahoo != nil, "nasdaq", c.Nasdaq != nil)

	ctx, cancel := context.WithCancel(ctx)
	var loops sync.WaitGroup
	defer loops.Wait()
	defer cancel()
	if c.FSC != nil {
		loops.Go(func() { every(ctx, 20*time.Minute, c.wakeKR, "kr prices", c.CollectKR) })
	}
	if c.Nasdaq != nil {
		loops.Go(func() { every(ctx, 24*time.Hour, nil, "us symbols", c.CollectSymbols) })
	}
	if c.Yahoo != nil {
		loops.Go(func() { every(ctx, time.Minute, c.wakeUS, "us prices", c.CollectUS) })
	}
	loops.Go(func() { every(ctx, 24*time.Hour, nil, "clean", c.Clean) })
	if c.Reconcile != nil {
		loops.Go(func() { every(ctx, 24*time.Hour, nil, "subscriptions", c.Reconcile) })
	}
	return keepLock(ctx, conn)
}

// Clean은 오래된 이벤트 기록과 쓰지 않는 미국 종목의 데이터를 지운다.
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

// CollectKR은 국내를 받고, 바뀐 것이 있으면 한 번 알린다.
func (c *Collector) CollectKR(ctx context.Context) error {
	return errors.Join(c.collectKR(ctx), c.announce(ctx, market.KR))
}

// announce는 그 시장과 지수의 바뀐 가격을 알린다. 수집이 실패했어도 그 전까지 받은 것은 알린다.
func (c *Collector) announce(ctx context.Context, name string) error {
	if ctx.Err() != nil {
		return nil // 다음에 켜질 때 알린다
	}
	return errors.Join(c.Store.AnnouncePrices(ctx, name), c.Store.AnnouncePrices(ctx, "INDEX"))
}

// collectKR은 받지 못한 날을 오래된 날부터 받는다. 처음이면 공급원이 주는 첫날부터다.
func (c *Collector) collectKR(ctx context.Context) error {
	yesterday := market.DateIn(c.Now(), market.Seoul).AddDate(0, 0, -1)
	days, err := c.Store.DaysToAsk(ctx, fsc.FirstDay, yesterday, c.Now())
	if err != nil {
		return err
	}
	saved := 0
	var failure error
	for _, date := range days {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if c.Now().Before(readyAt(date)) {
			break
		}
		day, err := c.FSC.Fetch(ctx, date)
		switch {
		case errors.Is(err, market.ErrRejected), errors.Is(err, market.ErrBlocked):
			return err // 다음 날을 물어도 같다
		case err != nil:
			// 한 날의 문제로 나머지가 밀리지 않게 하고, 그날은 다음 차례에 다시 묻는다.
			slog.Warn("kr day failed", "date", date.Format(time.DateOnly), "error", err)
			failure = err
			continue
		case day == nil:
			err = c.Store.MarkEmpty(ctx, date, c.Now())
		default:
			err = c.Store.SaveDay(ctx, day, c.Now())
			saved++
			slog.Info("kr day saved", "date", date.Format(time.DateOnly), "stocks", len(day.Stocks))
		}
		if err != nil {
			return err
		}
	}
	if saved > 0 {
		if err := c.Store.RefreshSummary(ctx, market.KR); err != nil {
			return err
		}
	}
	return failure
}

// readyAt은 그날의 데이터를 물어볼 만한 때다. 공휴일은 따지지 않으므로 일찍 물을 수는 있어도 늦지 않는다.
func readyAt(date time.Time) time.Time {
	next := date.AddDate(0, 0, 1)
	for !market.IsWeekday(next) {
		next = next.AddDate(0, 0, 1)
	}
	return time.Date(next.Year(), next.Month(), next.Day(), krReadyHour, 0, 0, 0, market.Seoul)
}

// CollectSymbols는 미국 종목 목록을 바꾼다.
func (c *Collector) CollectSymbols(ctx context.Context) error {
	list, err := c.Nasdaq.Fetch(ctx)
	if err != nil {
		return err
	}
	if err := c.Store.SaveUSInstruments(ctx, list, market.DateIn(c.Now(), market.NewYork)); err != nil {
		return err
	}
	slog.Info("us symbols saved", "count", len(list))
	return nil
}

// CollectUS는 미국을 받고, 바뀐 것이 있으면 한 번 알린다.
func (c *Collector) CollectUS(ctx context.Context) error {
	return errors.Join(c.collectUS(ctx), c.announce(ctx, market.US))
}

// collectUS는 줄에 있는 시계열을 하나씩 천천히 받는다. 줄이 비거나 막히면 돌아온다.
func (c *Collector) collectUS(ctx context.Context) error {
	for ctx.Err() == nil {
		until, err := c.Store.BlockedUntil(ctx, ProviderYahoo)
		if err != nil || c.Now().Before(until) {
			return err
		}
		expected, err := c.Store.ExpectedUSDay(ctx, yahoo.Settled(c.Now()))
		if err != nil {
			return err
		}
		task, err := c.Store.NextTask(ctx, expected, c.Now())
		if err != nil || task == nil {
			return err
		}
		blocked, err := c.collectOne(ctx, task, expected)
		if err != nil || blocked {
			return err
		}
		// 같은 간격으로 부르지 않게 조금씩 흔든다.
		sleep(ctx, c.YahooInterval+rand.N(c.YahooInterval/2+1), nil)
	}
	return ctx.Err()
}

func (c *Collector) collectOne(ctx context.Context, task *store.Task, expected time.Time) (blocked bool, err error) {
	if err := c.Store.MarkCollecting(ctx, task); err != nil {
		return false, err
	}
	now := c.Now()
	today := market.DateIn(now, market.NewYork)
	var from time.Time
	switch {
	case task.LastDate == nil:
		from = today.AddDate(0, -usHistoryMonths, 0)
	case task.NeedsFull(now):
		from = today.AddDate(-5, 0, 0) // 빠진 분할과 정정을 찾는다
		if task.FirstDate.Before(from) {
			from = *task.FirstDate
		}
	default:
		from = task.LastDate.AddDate(0, 0, -7)
	}
	// 받을 구간의 앞보다 이미 가진 값이 오래됐으면 사이가 비지 않게 이어 받는다.
	if task.LastDate != nil && from.After(*task.LastDate) {
		from = *task.LastDate
	}

	history, err := c.Yahoo.Fetch(ctx, task.Symbol, from, task.Ignored)
	if err == nil && task.FirstDate != nil && from.After(*task.FirstDate) {
		contradicts, checkError := c.Store.Contradicts(ctx, task, history.Bars)
		if checkError != nil {
			return false, checkError
		}
		if contradicts {
			slog.Warn("us series is collected again", "series", task.SeriesKey)
			from = *task.FirstDate
			sleep(ctx, c.YahooInterval, nil)
			history, err = c.Yahoo.Fetch(ctx, task.Symbol, from, task.Ignored)
		}
	}
	if err == nil && len(history.Bars) == 0 && task.LastDate == nil {
		err = errors.New("가격이 하나도 없다")
	}
	switch {
	case ctx.Err() != nil:
		return false, c.Store.Requeue(context.WithoutCancel(ctx), task)
	case errors.Is(err, market.ErrBlocked):
		until, blockError := c.Store.Block(ctx, ProviderYahoo, now, yahooWaits)
		slog.Warn("yahoo is blocking", "until", until)
		return true, errors.Join(blockError, c.Store.Requeue(ctx, task))
	case err != nil:
		giveUp := errors.Is(err, market.ErrUnknownSymbol) || task.Attempts+1 >= maxAttempts
		slog.Warn("us series failed", "series", task.SeriesKey, "attempts", task.Attempts+1, "error", err)
		return false, c.Store.Fail(ctx, task, err, now, now.Add(retryAfter(task.Attempts)), giveUp)
	}
	if err := c.Store.Unblock(ctx, ProviderYahoo); err != nil {
		return false, err
	}
	next := now
	if len(history.Bars) == 0 || history.Bars[len(history.Bars)-1].Date.Before(expected) {
		next = now.Add(time.Hour) // 아직 마지막 날이 들어오지 않았다
	}
	if err := c.Store.SaveHistory(ctx, task, history, from, now, next); err != nil {
		return false, err
	}
	slog.Info("us series saved", "series", task.SeriesKey, "days", len(history.Bars), "splits", len(history.Splits))
	return false, nil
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
}

// 앞에 있을수록 먼저 살펴볼 것이다.
const (
	StateBlocked = "BLOCKED"
	StateLate    = "LATE" // 와야 할 날의 값이 하루 넘게 오지 않았다
	StateOK      = "OK"
	StateOff     = "OFF" // 설정하지 않아 부르지 않는다
)

// Statuses는 국내, 미국, 지수의 상태다. 지수는 두 공급원에서 받으므로 더 나쁜 쪽을 따른다.
func (c *Collector) Statuses(ctx context.Context) ([]Status, error) {
	now := c.Now()
	totals, err := c.Store.Totals(ctx)
	if err != nil {
		return nil, err
	}
	statuses := make([]Status, 3)
	for i, source := range []string{market.KR, market.US, market.Index} {
		total := totals[source]
		statuses[i] = Status{Source: source, State: StateOff, DataThrough: total.Through, Count: total.Count, Failed: total.Failed}
	}
	kr, us, index := &statuses[0], &statuses[1], &statuses[2]
	if c.FSC != nil {
		today := market.DateIn(now, market.Seoul)
		missing, err := c.Store.FirstMissingKRDay(ctx, today.AddDate(0, 0, -14), today)
		if err != nil {
			return nil, err
		}
		kr.State = StateOK
		// 하루 전에 이미 물을 수 있던 날이 아직 비어 있으면 늦은 것이다.
		if kr.DataThrough == nil || missing != nil && now.Add(-24*time.Hour).After(readyAt(*missing)) {
			kr.State = StateLate
		}
	}
	if c.Yahoo != nil {
		until, err := c.Store.BlockedUntil(ctx, ProviderYahoo)
		if err != nil {
			return nil, err
		}
		expected, err := c.Store.ExpectedUSDay(ctx, yahoo.Settled(now.Add(-24*time.Hour)))
		if err != nil {
			return nil, err
		}
		us.State = StateOK
		switch {
		case now.Before(until):
			us.State, us.BlockedUntil = StateBlocked, &until
		case us.DataThrough == nil || us.DataThrough.Before(expected):
			us.State = StateLate
		}
	}
	index.State, index.BlockedUntil = us.State, us.BlockedUntil
	if severity[kr.State] > severity[us.State] {
		index.State, index.BlockedUntil = kr.State, kr.BlockedUntil
	}
	return statuses, nil
}

var severity = map[string]int{StateOff: 0, StateOK: 1, StateLate: 2, StateBlocked: 3}

// Recollect는 관리자가 누른 다시 받기다. keys가 비어 있으면 그 공급원의 실패를 모두 다시 받고 막힘도 푼다.
func (c *Collector) Recollect(ctx context.Context, source string, keys []string) (requeued int, err error) {
	if source != market.KR { // 국내는 시장 전체를 날짜로 받으므로 종목마다 실패하지 않는다
		if len(keys) == 0 {
			if err := c.Store.Unblock(ctx, ProviderYahoo); err != nil {
				return 0, err
			}
		}
		if requeued, err = c.Store.Retry(ctx, source, keys, c.Now()); err != nil {
			return 0, err
		}
		c.Wake()
	}
	if source != market.US {
		c.WakeKR()
	}
	return requeued, nil
}
