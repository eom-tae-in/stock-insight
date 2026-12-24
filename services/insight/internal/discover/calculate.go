package discover

import (
	"context"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/calculate"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/relation"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"golang.org/x/sync/errgroup"
)

// calculate는 후보를 모두 계산하고, 후보 수만큼 기준을 높여 판정한다. 끝난 찾기를 다시 계산할 때도 쓴다.
func (w *Worker) calculate(ctx context.Context, job *store.DiscoveryJob) ([]store.Candidate, error) {
	switch job.Target {
	case store.KRStock:
		return w.koreanStocks(ctx, job)
	case store.USStock:
		return w.americanStocks(ctx, job)
	}
	return w.keywords(ctx, job)
}

func (w *Worker) keywords(ctx context.Context, job *store.DiscoveryJob) ([]store.Candidate, error) {
	candidates, err := w.store.Candidates(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	stock, err := w.source.Stock(ctx, job.Base)
	if err != nil {
		return nil, err
	}
	benchmark := stock.Benchmark()
	prices, err := w.source.Prices(ctx, relation.Day, job.Base, benchmark)
	if err != nil {
		return nil, err
	}
	interests, err := w.source.Interest(ctx, relation.Day, keysOf(candidates)...)
	if err != nil {
		return nil, err
	}
	if err := present(prices...); err != nil {
		return nil, err
	}
	index := relation.NewIndex(relation.Day, prices[1].Value)
	results := make([]relation.Result, len(candidates))
	for i, interest := range interests {
		results[i] = relation.NewInterest(relation.Day, interest.Value).Relate(prices[0].Value, index, nil)
	}
	w.judge(candidates, results, relation.Day, func(int) string { return benchmark })
	return candidates, nil
}

func (w *Worker) americanStocks(ctx context.Context, job *store.DiscoveryJob) ([]store.Candidate, error) {
	candidates, err := w.store.Candidates(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	// 거래대금은 가격을 받은 뒤에 생기므로 고를 때의 값을 쓰지 않는다.
	found, err := w.source.Stocks(ctx, keysOf(candidates)...)
	if err != nil {
		return nil, err
	}
	stocks := map[string]source.Stock{}
	for _, stock := range found {
		stocks[stock.SeriesKey] = stock
	}
	candidates = slices.DeleteFunc(candidates, func(c store.Candidate) bool { return stocks[c.SeriesKey].SeriesKey == "" })
	if len(candidates) == 0 {
		return []store.Candidate{}, nil
	}

	unit := source.Unit(job.Base)
	interest, indexes, err := w.base(ctx, job.Base, unit, "US")
	if err != nil {
		return nil, err
	}
	prices, err := w.source.Prices(ctx, unit, keysOf(candidates)...)
	if err != nil {
		return nil, err
	}
	results := make([]relation.Result, len(candidates))
	for i, price := range prices {
		stock := stocks[candidates[i].SeriesKey]
		candidates[i].Stock = toFacts(&stock)
		results[i] = interest.Relate(price.Value, indexes[stock.Benchmark()].index, nil)
	}
	w.judge(candidates, results, unit, func(i int) string {
		stock := stocks[candidates[i].SeriesKey]
		return stock.Benchmark()
	})
	return candidates, nil
}

// koreanStocks는 국내 전 종목을 계산한다. 통과한 것만 돌려주고, 계산한 수는 job에 적는다.
func (w *Worker) koreanStocks(ctx context.Context, job *store.DiscoveryJob) ([]store.Candidate, error) {
	unit := source.Unit(job.Base)
	interest, indexes, err := w.base(ctx, job.Base, unit, "KR")
	if err != nil {
		return nil, err
	}
	stocks, err := w.korea.load(ctx)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	candidates, results := make([]store.Candidate, len(stocks)), make([]relation.Result, len(stocks))
	var group errgroup.Group
	group.SetLimit(runtime.GOMAXPROCS(0))
	const chunk = 100
	for from := 0; from < len(stocks); from += chunk {
		group.Go(func() error {
			for i := from; i < min(from+chunk, len(stocks)) && ctx.Err() == nil; i++ {
				stock, benchmark := &stocks[i], indexes[stocks[i].Benchmark()]
				price := stock.days
				if unit == relation.Week {
					price = price.Weeks(benchmark.line)
				}
				candidates[i] = store.Candidate{SeriesKey: stock.SeriesKey, Name: stock.Name, Stock: toFacts(&stock.Stock)}
				results[i] = interest.Relate(price, benchmark.index, nil)
			}
			return ctx.Err()
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	w.judge(candidates, results, unit, func(i int) string { return stocks[i].Benchmark() })
	job.Candidates = len(candidates)
	slog.Info("korean stocks calculated", "stocks", len(stocks), "took", time.Since(started).String())
	return slices.DeleteFunc(candidates, func(c store.Candidate) bool { return !passed(c) }), nil
}

type benchmark struct {
	line  relation.Line
	index *relation.Index
}

// base는 기준 관심도와 그 나라의 지수를 받는다.
func (w *Worker) base(
	ctx context.Context, key string, unit relation.Unit, country string,
) (*relation.Interest, map[string]benchmark, error) {
	interest, err := w.source.Interest(ctx, unit, key)
	if err != nil {
		return nil, nil, err
	}
	keys := source.Benchmarks(country)
	prices, err := w.source.Prices(ctx, unit, keys...)
	if err != nil {
		return nil, nil, err
	}
	if err := present(append(prices, interest...)...); err != nil {
		return nil, nil, err
	}
	indexes := map[string]benchmark{}
	for i, key := range keys {
		indexes[key] = benchmark{prices[i].Value, relation.NewIndex(unit, prices[i].Value)}
	}
	return relation.NewInterest(unit, interest[0].Value), indexes, nil
}

// present는 모든 후보가 같이 쓰는 시계열에 값이 있는지 본다. 없이 계산하면 "관계 없음"으로 잘못 끝난다.
func present(series ...*source.Series) error {
	for _, one := range series {
		if one.Value.Empty() {
			return fmt.Errorf("%s의 값이 없다(%s)", one.SeriesKey, one.State)
		}
	}
	return nil
}

// judge는 계산할 수 있었던 후보의 수만큼 우연일 확률을 올려 판정한다.
func (w *Worker) judge(
	candidates []store.Candidate, results []relation.Result, unit relation.Unit, benchmark func(int) string,
) {
	var chances []float64
	for _, result := range results {
		if result.Enough {
			chances = append(chances, result.Chance)
		}
	}
	chances = relation.Adjust(chances)
	for i, result := range results {
		chance := 1.0
		if result.Enough {
			chance, chances = chances[0], chances[1:]
		}
		key := benchmark(i)
		candidates[i].Chance = chance
		candidates[i].Relation = calculate.Judge(result, chance, &key, unit, w.now())
	}
}

func passed(c store.Candidate) bool {
	return c.Relation != nil && (c.Relation.Verdict == relation.Clear || c.Relation.Verdict == relation.Moderate)
}

func toFacts(stock *source.Stock) *store.StockFacts {
	return &store.StockFacts{
		Ticker: stock.Ticker, Market: stock.Market, ProductType: stock.ProductType, Leveraged: stock.Leveraged,
		MarketCap: stock.MarketCap, AverageTradingValue: stock.AverageTradingValue,
	}
}

func keysOf(candidates []store.Candidate) []string {
	keys := make([]string, len(candidates))
	for i, candidate := range candidates {
		keys[i] = candidate.SeriesKey
	}
	return keys
}
