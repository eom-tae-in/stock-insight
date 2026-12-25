package api

import (
	"context"
	"net/http"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/metrics"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/yahoo"
)

// 첫 주의 YoY까지 계산하려면 보여 주는 5년보다 65주가 더 필요하다. 달은 12개월이다.
const warmUp = 66 * 7

type priceSeries struct {
	SeriesKey string      `json:"series_key"`
	Name      string      `json:"name"`
	Currency  *string     `json:"currency"`
	Interval  string      `json:"interval"`
	State     string      `json:"state"`
	UpdatedAt *time.Time  `json:"updated_at"`
	Range     dateRange   `json:"range"`
	Points    []point     `json:"points"`
	Missing   []dateRange `json:"missing"`
	Splits    []split     `json:"splits"`
}

type dateRange struct {
	Start *string `json:"start"`
	End   *string `json:"end"`
}

type point struct {
	Date        string   `json:"date"`
	Open        float64  `json:"open"`
	High        float64  `json:"high"`
	Low         float64  `json:"low"`
	Close       float64  `json:"close"`
	Volume      float64  `json:"volume"`
	TradedClose float64  `json:"traded_close"`
	Average     *float64 `json:"average"`
	YoY         *float64 `json:"yoy_percent"`
	Gap         *float64 `json:"gap_percent"`
}

type split struct {
	Date string  `json:"date"`
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

func (a *API) getPriceSeries(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	keys, err := seriesKeys(query["keys"], 20)
	if err != nil {
		return err
	}
	interval := metrics.Interval(query.Get("interval"))
	if interval != metrics.Day && interval != metrics.Week && interval != metrics.Month {
		return invalid("interval은 day, week, month 중 하나다")
	}
	listings, err := a.find(r, keys)
	if err != nil {
		return err
	}
	now := a.Now()
	calendars := a.calendars(now)
	result := make([]*priceSeries, 0, len(listings))
	for _, listing := range listings {
		series, err := a.series(r, listing, calendars, interval, now)
		if err != nil {
			return err
		}
		result = append(result, series)
	}
	return writeJSON(w, http.StatusOK, map[string]any{"series": result})
}

// calendars는 한 요청에서 읽은 달력이다. 나라마다 하나라 종목마다 다시 읽지 않는다.
type calendars struct {
	store *store.Store
	from  time.Time
	read  map[string]*store.Calendar
}

func (a *API) calendars(now time.Time) *calendars {
	return &calendars{a.Store, firstDay(now), map[string]*store.Calendar{}}
}

func (c *calendars) of(ctx context.Context, name string) (*store.Calendar, error) {
	if calendar := c.read[name]; calendar != nil {
		return calendar, nil
	}
	calendar, err := c.store.ReadCalendar(ctx, name, c.from)
	if err == nil {
		c.read[name] = calendar
	}
	return calendar, err
}

// firstDay는 계산에 필요한 첫날이다.
func firstDay(now time.Time) time.Time {
	return fiveYearsAgo(now).AddDate(0, 0, -warmUp)
}

func fiveYearsAgo(now time.Time) time.Time {
	return market.DateIn(now, market.Seoul).AddDate(-5, 0, 0)
}

func (a *API) series(
	r *http.Request, listing store.Listing, calendars *calendars, interval metrics.Interval, now time.Time,
) (*priceSeries, error) {
	since := fiveYearsAgo(now)
	data, err := a.Store.ReadSeries(r.Context(), listing.ID, firstDay(now))
	if err != nil {
		return nil, err
	}
	calendar, err := calendars.of(r.Context(), listing.Calendar)
	if err != nil {
		return nil, err
	}
	result := &priceSeries{
		SeriesKey: listing.SeriesKey,
		Name:      listing.Name,
		Currency:  currency(listing),
		Interval:  string(interval),
		Points:    []point{},
		Missing:   []dateRange{},
		Splits:    []split{},
	}
	result.State, result.UpdatedAt = status(listing, data, calendar, now)
	if len(data.Prices) == 0 {
		return result, nil
	}

	first, last := data.Prices[0].Date, data.Prices[len(data.Prices)-1].Date
	// 마지막 가격 뒤의 예정일까지 있어야 주와 달이 끝났는지 안다. 상장 폐지된 종목은 더 거래될 날이 없다.
	horizon := last
	if listing.Listed {
		horizon = last.AddDate(0, 0, 45)
	}
	days := calendar.Between(first, horizon, data.Halted)
	for _, price := range data.Prices {
		if !price.Date.Before(since) {
			result.Range = dateRange{text(price.Date), text(last)}
			break
		}
	}
	for _, p := range metrics.Calculate(interval, days, data.Prices) {
		if !p.Date.Before(since) {
			result.Points = append(result.Points, point{
				p.Date.Format(time.DateOnly), p.Open, p.High, p.Low, p.Close, p.Volume, p.TradedClose, p.Average, p.YoY, p.Gap,
			})
		}
	}
	for _, missing := range metrics.Missing(days, data.Prices) {
		if missing.End.Before(since) {
			continue
		}
		if missing.Start.Before(since) {
			missing.Start = since
		}
		result.Missing = append(result.Missing, dateRange{text(missing.Start), text(missing.End)})
	}
	for _, s := range data.Splits {
		if !s.Date.Before(since) {
			result.Splits = append(result.Splits, split{s.Date.Format(time.DateOnly), s.From, s.To})
		}
	}
	return result, nil
}

func currency(listing store.Listing) *string {
	name := "KRW"
	switch {
	case listing.Kind == market.Index:
		return nil
	case listing.Calendar == market.US:
		name = "USD"
	}
	return &name
}

func text(date time.Time) *string {
	formatted := date.Format(time.DateOnly)
	return &formatted
}

// status는 수집 상태와 마지막으로 성공한 때다.
func status(listing store.Listing, data *store.Series, calendar *store.Calendar, now time.Time) (string, *time.Time) {
	if listing.Calendar == market.KR {
		if len(data.Prices) == 0 && len(data.Halted) == 0 {
			return "NOT_COLLECTED", nil
		}
		if listing.Listed && late(calendar, now) {
			return "DELAYED", calendar.ArrivedAt
		}
		return "READY", calendar.ArrivedAt
	}
	if data.Collection == nil {
		return "NOT_COLLECTED", nil
	}
	state := data.Collection.State
	if state == "READY" && listing.Listed && (listing.Kind == market.Index || data.Collection.Subscribed) && len(data.Prices) > 0 {
		// 장이 끝나고 하루가 다 지나도록 들어오지 않았으면 늦은 것이다.
		due := calendar.Next(data.Prices[len(data.Prices)-1].Date)
		if !due.After(yahoo.Settled(now.Add(-12 * time.Hour))) {
			state = "DELAYED"
		}
	}
	return state, data.Collection.LastSuccessAt
}

// late는 국내 데이터가 들어올 때가 지났는데 없는 경우다. 다음 영업일 저녁까지는 기다린다.
func late(calendar *store.Calendar, now time.Time) bool {
	if calendar.Latest == nil {
		return true
	}
	arrives := calendar.Next(calendar.Next(*calendar.Latest))
	return now.After(time.Date(arrives.Year(), arrives.Month(), arrives.Day(), 20, 0, 0, 0, market.Seoul))
}
