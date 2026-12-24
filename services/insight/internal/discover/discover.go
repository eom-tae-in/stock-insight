// Package discover는 관계 높은 키워드와 종목을 찾는다. 후보를 고르고, 데이터를 모으고, 계산하는 단계마다 DB에 적어
// 서비스가 다시 켜져도 하던 곳에서 이어서 한다. 규칙은 ADR-0014와 ADR-0031에 있다.
package discover

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/llm"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/work"
)

const (
	pollCollection = 2 * time.Second
	pollQuota      = 10 * time.Minute
	slowestRetry   = 2 * time.Minute // 사용자가 기다리므로 오래 쉬지 않는다
	// patience 안에 끝나지 않은 단계는 온 것만으로 계산하거나 실패로 끝낸다. 수집이 네 번 만에 포기하는 31분보다 길다.
	patience = time.Hour
	// longestWait는 한도가 풀리기를 기다리는 가장 긴 시간이다. 한도는 달마다 새로 생긴다.
	longestWait = 35 * 24 * time.Hour
)

// Selector는 후보를 고른다. cost는 든 돈(나노달러)이다.
type Selector interface {
	Select(ctx context.Context, kind llm.Kind, subject string) (names []string, cost int64, err error)
}

// Worker는 진행 중인 찾기를 한 단계씩 나아가게 한다. 여러 대가 떠도 같은 찾기를 함께 집지 않는다.
type Worker struct {
	*work.Loop

	store    *store.Store
	source   *source.Client
	selector Selector // Claude의 열쇠가 없으면 nil
	budget   int64    // 한 달에 Claude에 쓸 돈(나노달러)
	now      func() time.Time
	korea    *koreanMarket
	tickers  tickers
}

// NewWorker는 아직 돌지 않는 Worker를 만든다. selector가 nil이면 국내 종목만 찾을 수 있다.
func NewWorker(
	data *store.Store, client *source.Client, selector Selector, budget int64, now func() time.Time,
) *Worker {
	w := &Worker{
		store: data, source: client, selector: selector, budget: budget, now: now,
		korea: &koreanMarket{source: client, now: now},
	}
	w.Loop = work.NewLoop("discoveries", 2, time.Second, w.Step)
	return w
}

var errNoSelector = errors.New("후보를 고를 Claude의 열쇠가 없다")

// Start는 찾기를 시작한다. 이미 있으면 그것을 준다. 기준 시계열이 없으면 source.ErrNotFound다.
func (w *Worker) Start(ctx context.Context, base, target string) (id string, created bool, err error) {
	existing, err := w.store.FindDiscovery(ctx, base, target, w.now())
	if err != nil {
		return "", false, err
	}
	if existing != nil {
		return existing.ID, false, nil
	}
	if target == store.KRStock {
		page, err := w.source.ClosingPrices(ctx, 0, nil, 1)
		if err != nil {
			return "", false, err
		}
		if len(page.Items) == 0 {
			return "", false, ErrNoPrices
		}
	} else if w.selector == nil {
		return "", false, errNoSelector
	}
	if _, err := w.subject(ctx, base); err != nil {
		return "", false, err
	}
	id, created, err = w.store.StartDiscovery(ctx, base, target, w.now())
	if created {
		w.Wake()
	}
	return id, created, err
}

// subject는 Claude에 보낼 이름이다. 종목이면 종목명, 관심도면 검색어다.
func (w *Worker) subject(ctx context.Context, base string) (string, error) {
	if source.IsStock(base) {
		stock, err := w.source.Stock(ctx, base)
		if err != nil {
			return "", err
		}
		return stock.Name, nil
	}
	keys, err := w.source.InterestKeys(ctx, base)
	if err != nil {
		return "", err
	}
	if len(keys) != 1 {
		return "", fmt.Errorf("%w: %s", source.ErrNotFound, base)
	}
	return keys[0].Keyword, nil
}

// errHopeless는 다시 해도 같은 결과라 찾기를 실패로 끝낼 오류다.
var errHopeless = errors.New("찾기를 끝낼 수 없다")

// Step은 찾기 하나를 한 단계 나아가게 한다. 할 일이 없으면 false다.
func (w *Worker) Step(ctx context.Context) (bool, error) {
	job, err := w.store.NextDiscovery(ctx, w.now())
	if job == nil || err != nil {
		return false, err
	}
	before := *job
	next, candidates, err := w.advance(ctx, job)
	if err != nil {
		if ctx.Err() != nil {
			return false, nil
		}
		slog.Warn("discovery did not advance",
			"discovery", job.ID, "target", job.Target, "stage", job.Stage, "attempts", job.Attempts, "error", err)
		*job, candidates = before, nil // 반쯤 고친 것은 버린다
		job.Attempts++
		wait := work.Backoff(before.Attempts)
		if job.State != store.Succeeded {
			wait = min(wait, slowestRetry)
			if errors.Is(err, errHopeless) || errors.Is(err, source.ErrNotFound) || w.late(job) {
				w.fail(job)
			}
		}
		next = w.now().Add(wait)
	} else {
		job.Attempts = 0
	}
	return true, w.store.SaveDiscovery(ctx, job, next, candidates)
}

func (w *Worker) advance(
	ctx context.Context, job *store.DiscoveryJob,
) (next time.Time, candidates []store.Candidate, err error) {
	switch {
	case job.Stage == store.Selecting:
		return w.selecting(ctx, job)
	case job.Stage == store.Collecting:
		arrived, next, err := w.collect(ctx, job)
		if arrived {
			w.enter(job, store.Calculating, job.Candidates)
		}
		return next, nil, err
	case job.Target == store.KRStock && job.Stage == store.Calculating:
		// 후보의 가격은 늘 있다. 기준 관심도만 있으면 된다.
		if arrived, next, err := w.collect(ctx, job); !arrived || err != nil {
			return next, nil, err
		}
	}
	candidates, err = w.calculate(ctx, job)
	if err != nil {
		return next, nil, err
	}
	w.finish(job, candidates)
	return w.now(), candidates, nil
}

func (w *Worker) enter(job *store.DiscoveryJob, stage string, total int) {
	job.State, job.Stage, job.StageSince, job.Requested = store.Running, stage, w.now(), false
	job.Done, job.Total = 0, total
}

func (w *Worker) wait(job *store.DiscoveryJob) time.Time {
	if job.State != store.WaitingQuota {
		job.State, job.StageSince = store.WaitingQuota, w.now()
	}
	return w.now().Add(pollQuota)
}

func (w *Worker) resume(job *store.DiscoveryJob) {
	if job.State == store.WaitingQuota {
		job.State, job.StageSince = store.Running, w.now()
	}
}

// late는 이 단계를 너무 오래 한 것이다. 한도를 기다리는 동안은 달이 바뀔 때까지 참는다.
func (w *Worker) late(job *store.DiscoveryJob) bool {
	limit := patience
	if job.State == store.WaitingQuota {
		limit = longestWait
	}
	return w.now().Sub(job.StageSince) > limit
}

func (w *Worker) finish(job *store.DiscoveryJob, candidates []store.Candidate) {
	count := 0
	for _, candidate := range candidates {
		if passed(candidate) {
			count++
		}
	}
	if job.Target != store.KRStock {
		job.Candidates = len(candidates)
	}
	if job.State != store.Succeeded {
		// 다시 계산해도 보관하는 날은 늘지 않는다.
		now := w.now()
		job.FinishedAt = &now
	}
	job.State, job.Stage, job.Passed = store.Succeeded, store.Done, &count
	job.Done, job.Total, job.Calculated = job.Candidates, job.Candidates, job.Wanted
}

func (w *Worker) fail(job *store.DiscoveryJob) {
	now := w.now()
	job.State, job.FinishedAt = store.Failed, &now
}

// selecting은 Claude가 고른 이름을 시계열로 바꾼다.
func (w *Worker) selecting(ctx context.Context, job *store.DiscoveryJob) (time.Time, []store.Candidate, error) {
	subject, err := w.subject(ctx, job.Base)
	if err != nil {
		return time.Time{}, nil, err
	}
	names, affordable, err := w.choose(ctx, job.Target, subject)
	if err != nil {
		return time.Time{}, nil, err
	}
	if !affordable {
		if w.late(job) {
			return time.Time{}, nil, errors.New("이번 달 Claude 예산이 풀리지 않았다")
		}
		return w.wait(job), nil, nil
	}
	var candidates []store.Candidate
	if job.Target == store.Keyword {
		candidates, err = w.resolve(ctx, names)
	} else {
		candidates, err = w.match(ctx, names)
	}
	if err != nil {
		return time.Time{}, nil, err
	}
	if len(candidates) == 0 {
		w.finish(job, candidates)
		return w.now(), candidates, nil
	}
	w.enter(job, store.Collecting, len(candidates))
	job.Candidates = len(candidates)
	return w.now(), candidates, nil
}

func (w *Worker) month() time.Time {
	now := w.now().UTC()
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// Spending은 이번 달에 Claude에 쓴 돈과 한도(나노달러)다.
func (w *Worker) Spending(ctx context.Context) (month time.Time, used, limit int64, err error) {
	month = w.month()
	used, err = w.store.Spent(ctx, month)
	return month, used, w.budget, err
}

// choose는 30일 안에 고른 것이 있으면 그것을, 없으면 Claude에 묻는다. 이번 달 돈이 모자라면 affordable이 false다.
func (w *Worker) choose(ctx context.Context, target, subject string) (names []string, affordable bool, err error) {
	names, found, err := w.store.Selection(ctx, target, subject, w.now())
	if found || err != nil {
		return names, true, err
	}
	if w.selector == nil {
		return nil, false, errNoSelector
	}
	month := w.month()
	// 먼저 적어야 부르다가 멈춰도 쓴 돈을 잊지 않는다.
	affordable, err = w.store.Spend(ctx, month, llm.MaxCost, w.budget)
	if !affordable || err != nil {
		return nil, false, err
	}
	kind := llm.Keywords
	if target == store.USStock {
		kind = llm.Tickers
	}
	names, cost, err := w.selector.Select(ctx, kind, subject)
	if returned := w.store.GiveBack(context.WithoutCancel(ctx), month, llm.MaxCost-cost); returned != nil {
		slog.Error("unused budget was not returned", "error", returned)
	}
	if errors.Is(err, llm.ErrRefused) {
		err = fmt.Errorf("%w: %w", errHopeless, err)
	}
	if err != nil {
		return nil, true, err
	}
	return names, true, w.store.SaveSelection(ctx, target, subject, names, w.now())
}

func (w *Worker) resolve(ctx context.Context, names []string) ([]store.Candidate, error) {
	candidates, seen := []store.Candidate{}, map[string]bool{}
	for _, name := range names {
		key, err := w.source.ResolveKeyword(ctx, name)
		if errors.Is(err, source.ErrRejected) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !seen[key.SeriesKey] {
			seen[key.SeriesKey] = true
			candidates = append(candidates, store.Candidate{SeriesKey: key.SeriesKey, Name: name})
		}
	}
	return candidates, nil
}

func (w *Worker) match(ctx context.Context, names []string) ([]store.Candidate, error) {
	stocks, err := w.tickers.load(ctx, w.source, w.now())
	if err != nil {
		return nil, err
	}
	candidates, seen := []store.Candidate{}, map[string]bool{}
	for _, name := range names {
		stock, known := stocks[plain(name)]
		if known && !seen[stock.SeriesKey] {
			seen[stock.SeriesKey] = true
			candidates = append(candidates, store.Candidate{
				SeriesKey: stock.SeriesKey, Name: stock.Name, Stock: toFacts(&stock),
			})
		}
	}
	return candidates, nil
}

// collect는 아직 없는 시계열을 수집하게 하고, 계산할 만큼 왔는지 본다. 아니면 next에 다시 본다.
func (w *Worker) collect(ctx context.Context, job *store.DiscoveryJob) (arrived bool, next time.Time, err error) {
	candidates, err := w.store.Candidates(ctx, job.ID)
	if err != nil {
		return false, next, err
	}
	keys := keysOf(candidates)
	if !job.Requested {
		// 한 번만 부탁한다. 다시 부탁하면 수집 서비스가 포기한 것을 또 시작한다.
		if err := w.source.Collect(ctx, job.Base); err != nil {
			return false, next, err
		}
		if err := w.source.Collect(ctx, keys...); err != nil {
			return false, next, err
		}
		job.Requested = true
	}
	states, err := w.source.States(ctx, job.Base)
	if err != nil {
		return false, next, err
	}
	found, err := w.source.States(ctx, keys...)
	if err != nil {
		return false, next, err
	}
	base := progressOf(states[job.Base])
	if base == gone {
		return false, next, fmt.Errorf("%w: %s를 수집하지 못했다", errHopeless, job.Base)
	}
	counts := map[progress]int{}
	for _, key := range keys {
		counts[progressOf(found[key])]++
	}
	job.Done = counts[ready] + counts[gone]
	switch late := w.late(job); {
	case base == ready && (job.Done == len(keys) || late && counts[ready] > 0):
		return true, w.now(), nil
	case late:
		return false, next, errors.New("수집이 끝나지 않았다")
	case base != coming && counts[coming] == 0:
		return false, w.wait(job), nil
	}
	w.resume(job)
	return false, w.now().Add(pollCollection), nil
}

type progress int

const (
	coming  progress = iota
	ready            // 값이 있다
	blocked          // 공급원의 한도를 기다린다
	gone             // 수집하지 못했다
)

func progressOf(state string) progress {
	switch state {
	case "READY", "DELAYED":
		return ready
	case "WAITING_QUOTA":
		return blocked
	case "QUEUED", "COLLECTING":
		return coming
	}
	return gone
}

// tickers는 미국 종목을 티커로 찾는다. 상장은 하루에 한 번 바뀌므로 하루 동안 둔다.
type tickers struct {
	mu       sync.Mutex
	loadedAt time.Time
	stocks   map[string]source.Stock
}

func (t *tickers) load(ctx context.Context, client *source.Client, now time.Time) (map[string]source.Stock, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stocks != nil && now.Sub(t.loadedAt) < 24*time.Hour {
		return t.stocks, nil
	}
	list, err := client.Listed(ctx, "US")
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, errors.New("미국 종목 목록이 없다")
	}
	stocks := make(map[string]source.Stock, len(list))
	for _, stock := range list {
		// 기호를 빼면 우선주(BRK$B)가 보통주(BRK.B)와 같아진다. 보통주가 먼저다.
		if name := plain(stock.Ticker); name == strings.ReplaceAll(stock.Ticker, ".", "") || stocks[name].Ticker == "" {
			stocks[name] = stock
		}
	}
	t.stocks, t.loadedAt = stocks, now
	return stocks, nil
}

// plain은 BRK.B, BRK-B, BRK/B를 같게 본다.
func plain(ticker string) string {
	result := make([]rune, 0, len(ticker))
	for _, letter := range ticker {
		switch {
		case letter >= 'a' && letter <= 'z':
			result = append(result, letter-'a'+'A')
		case letter >= 'A' && letter <= 'Z', letter >= '0' && letter <= '9':
			result = append(result, letter)
		}
	}
	return string(result)
}
