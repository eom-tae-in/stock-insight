// Package calculate는 시계열을 받아 관계를 계산하고, 데이터가 바뀌면 다시 계산한다.
package calculate

import (
	"context"
	"errors"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/relation"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"golang.org/x/sync/errgroup"
)

// errComing은 처음 받는 중이라 아직 값이 없는 경우다.
var errComing = errors.New("시계열을 받는 중이다")

// Pair는 최근 데이터의 기본 기간으로 카드의 판정을 만든다.
func Pair(ctx context.Context, client *source.Client, pair store.Pair, now time.Time) (*store.Relation, error) {
	unit := source.Unit(pair.Interest)
	data, err := load(ctx, client, pair, unit)
	if errors.Is(err, source.ErrNotFound) {
		// 두 서비스가 모르는 키다. 다시 해도 같으므로 데이터 부족으로 끝낸다.
		return toRelation(relation.Result{}, nil, unit, now), nil
	}
	if err != nil {
		return nil, err
	}
	for _, series := range []*source.Series{data.interest, data.stock, data.index} {
		if series.Coming() {
			return nil, errComing
		}
	}
	result := relation.NewInterest(unit, data.interest.Value).
		Relate(data.stock.Value, relation.NewIndex(unit, data.index.Value), nil)
	return toRelation(result, &data.index.SeriesKey, unit, now), nil
}

func toRelation(result relation.Result, benchmark *string, unit relation.Unit, now time.Time) *store.Relation {
	return Judge(result, result.Chance, benchmark, unit, now)
}

// Judge는 계산한 것을 저장할 판정으로 바꾼다. 후보가 여럿이면 chance는 relation.Adjust로 고친 확률이다.
func Judge(
	result relation.Result, chance float64, benchmark *string, unit relation.Unit, now time.Time,
) *store.Relation {
	verdict := result.Judge(chance)
	period := result.Period
	if period.Empty() {
		// 데이터가 없어도 어느 기간을 보려 했는지는 알려 준다.
		period = unit.DefaultPeriod(store.Today(now).AddDate(0, 0, -1))
	}
	return &store.Relation{
		Benchmark: benchmark, Verdict: verdict.Verdict, Direction: verdict.Direction, LagWeeks: verdict.LagWeeks,
		Correlation: verdict.Correlation, From: period.From, To: period.To, CalculatedAt: now,
	}
}

type pairData struct{ interest, stock, index *source.Series }

func load(ctx context.Context, client *source.Client, pair store.Pair, unit relation.Unit) (*pairData, error) {
	stock, err := client.Stock(ctx, pair.Stock)
	if err != nil {
		return nil, err
	}
	return loadWith(ctx, client, pair, stock.Benchmark(), unit)
}

func loadWith(
	ctx context.Context, client *source.Client, pair store.Pair, benchmark string, unit relation.Unit,
) (*pairData, error) {
	var data pairData
	group, ctx := errgroup.WithContext(ctx)
	group.Go(func() error {
		interest, err := client.Interest(ctx, unit, pair.Interest)
		if err == nil {
			data.interest = interest[0]
		}
		return err
	})
	group.Go(func() error {
		prices, err := client.Prices(ctx, unit, pair.Stock, benchmark)
		if err == nil {
			data.stock, data.index = prices[0], prices[1]
		}
		return err
	})
	return &data, group.Wait()
}

// Evidence는 근거 보기에 쓰는 계산이다.
type Evidence struct {
	Relation   store.Relation
	Confidence string
	Sample     float64
	Lags       []relation.Lag
	Surge      relation.Surge
	Trend      relation.Trend
	Cycle      relation.Cycle
}

// Explain은 고른 기간과 수익률 기준으로 그 자리에서 계산한다. period가 nil이면 카드와 같은 기간이다.
// 참고 값(급증, 추세, 사이클)은 고른 기간과 관계없이 가진 데이터 전체로 계산한다.
func Explain(
	ctx context.Context, client *source.Client, pair store.Pair, period *relation.Period, excess bool, now time.Time,
) (*Evidence, error) {
	unit := source.Unit(pair.Interest)
	stock, err := client.Stock(ctx, pair.Stock)
	if err != nil {
		return nil, err
	}
	var data, weekly *pairData
	group, inner := errgroup.WithContext(ctx)
	group.Go(func() (err error) {
		weekly, err = loadWith(inner, client, pair, stock.Benchmark(), relation.Week)
		return err
	})
	if unit != relation.Week {
		group.Go(func() (err error) {
			data, err = loadWith(inner, client, pair, stock.Benchmark(), unit)
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	if data == nil {
		data = weekly
	}

	var index, weeklyIndex *relation.Index
	var market *relation.Weekly
	if excess {
		index = relation.NewIndex(unit, data.index.Value)
		weeklyIndex, market = relation.NewIndex(relation.Week, weekly.index.Value), &weekly.index.Weekly
	}
	result := relation.NewInterest(unit, data.interest.Value).Relate(data.stock.Value, index, period)
	return &Evidence{
		Relation:   *toRelation(result, &data.index.SeriesKey, unit, now),
		Confidence: result.Judge(result.Chance).Confidence,
		Sample:     result.Sample,
		Lags:       result.Lags,
		Surge:      relation.Surges(weekly.interest.Value, weekly.stock.Value, weeklyIndex),
		Trend:      relation.Trends(weekly.interest.Weekly, weekly.stock.Weekly, market),
		Cycle:      relation.Cycles(weekly.interest.Weekly, weekly.stock.Weekly),
	}, nil
}
