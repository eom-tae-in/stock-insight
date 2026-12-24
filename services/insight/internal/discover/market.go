package discover

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/relation"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/source"
)

const (
	pageSize = 200
	copies   = 3 // 받는 사이에 판이 바뀌면 처음부터 다시 받는 횟수
	// kept는 계산에 쓰는 기간이다. 기본 기간 2년에, 갱신이 멈춘 관심도가 남아 있는 90일과 여유를 더했다.
	kept = 3 // 년
)

// ErrNoPrices는 국내 가격이 아직 하나도 없는 것이다.
var ErrNoPrices = errors.New("국내 종목의 가격이 없다")

type listed struct {
	source.Stock
	days relation.Line
}

// koreanMarket은 국내 전 종목의 종가를 메모리에 복사해 둔다. 판이 바뀌었을 때만 다시 받는다.
type koreanMarket struct {
	source *source.Client
	now    func() time.Time

	mu       sync.Mutex
	revision int64
	stocks   []listed
}

// load는 지금 판의 종가를 준다. 받은 것은 고치지 않으므로 여럿이 함께 써도 된다.
func (m *koreanMarket) load(ctx context.Context) ([]listed, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.revision != 0 {
		_, err := m.source.ClosingPrices(ctx, m.revision, nil, 1)
		if err == nil {
			return m.stocks, nil
		}
		if !errors.Is(err, source.ErrRevisionChanged) {
			return nil, err
		}
	}
	var err error
	for range copies {
		if err = m.copy(ctx); !errors.Is(err, source.ErrRevisionChanged) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	return m.stocks, nil
}

func (m *koreanMarket) copy(ctx context.Context) error {
	started := time.Now()
	stocks, err := m.source.Listed(ctx, "KR")
	if err != nil {
		return err
	}
	facts := make(map[string]source.Stock, len(stocks))
	for _, stock := range stocks {
		facts[stock.SeriesKey] = stock
	}
	from := m.now().AddDate(-kept, 0, 0)
	var revision int64
	var cursor *string
	all := make([]listed, 0, len(stocks))
	for {
		page, err := m.source.ClosingPrices(ctx, revision, cursor, pageSize)
		if err != nil {
			return err
		}
		revision, cursor = page.Revision, page.Next
		for _, item := range page.Items {
			stock, known := facts[item.SeriesKey]
			if !known || len(item.Dates) != len(item.Closes) {
				continue
			}
			points := make([]relation.Point, 0, len(item.Dates))
			for i, text := range item.Dates {
				date, err := time.Parse(time.DateOnly, text)
				if err != nil {
					return err
				}
				if date.After(from) {
					points = append(points, relation.Point{Date: date, Value: item.Closes[i]})
				}
			}
			all = append(all, listed{stock, relation.NewLine(relation.Day, points)})
		}
		if cursor == nil {
			break
		}
	}
	if len(all) == 0 {
		return ErrNoPrices
	}
	m.revision, m.stocks = revision, all
	slog.Info("closing prices copied", "stocks", len(all), "revision", revision, "took", time.Since(started).String())
	return nil
}
