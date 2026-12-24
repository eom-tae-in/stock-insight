package api

import (
	"net/http"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/metrics"
	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/store"
)

type interestSeries struct {
	SeriesKey  string      `json:"series_key"`
	Provider   string      `json:"provider"`
	Keyword    string      `json:"keyword"`
	Conditions conditions  `json:"conditions"`
	Interval   string      `json:"interval"`
	Resolution string      `json:"resolution"`
	State      string      `json:"state"`
	UpdatedAt  *time.Time  `json:"updated_at"`
	Revision   *int64      `json:"revision"`
	Range      dateRange   `json:"range"`
	Points     []point     `json:"points"`
	Missing    []dateRange `json:"missing"`
}

// conditions는 키를 만든 조건이다. 부르는 쪽은 키를 읽지 않으므로 따로 준다.
type conditions struct {
	Device string   `json:"device,omitempty"`
	Gender string   `json:"gender,omitempty"`
	Ages   []string `json:"ages,omitempty"`
	Geo    string   `json:"geo,omitempty"`
}

type dateRange struct {
	Start *string `json:"start"`
	End   *string `json:"end"`
}

type point struct {
	Date    string    `json:"date"`
	Covers  dateRange `json:"covers"`
	Value   float64   `json:"value"`
	Average *float64  `json:"average"`
	YoY     *float64  `json:"yoy_percent"`
}

func (a *API) getInterestSeries(w http.ResponseWriter, r *http.Request) error {
	query, err := parseQuery(r)
	if err != nil {
		return err
	}
	texts, err := seriesKeys(query["keys"], 20)
	if err != nil {
		return err
	}
	interval := metrics.Interval(query.Get("interval"))
	if interval != metrics.Day && interval != metrics.Week && interval != metrics.Month {
		return invalid("interval은 day, week, month 중 하나다")
	}
	keys, err := parseKeys(texts)
	if err != nil {
		return err
	}
	records, err := a.Store.Read(r.Context(), texts)
	if err != nil {
		return err
	}
	result := make([]*interestSeries, len(keys))
	for i, key := range keys {
		result[i] = toSeries(key, records[key.String()], interval, a.Now())
	}
	return writeJSON(w, http.StatusOK, map[string]any{"series": result})
}

func toSeries(key interest.Key, record store.Record, interval metrics.Interval, now time.Time) *interestSeries {
	// 받기 전에도 화면이 어떤 단위로 올지 알게 한다.
	series := interest.Series{Step: 1}
	if key.Provider == interest.Google {
		series.Step = 7
	}
	result := &interestSeries{
		SeriesKey:  key.String(),
		Provider:   key.Provider,
		Keyword:    key.Keyword,
		Conditions: conditions{key.Device, key.Gender, key.Ages, key.Geo},
		Interval:   string(interval),
		Resolution: string(metrics.Resolution(interval, series)),
		State:      status(key.Provider, record, now),
		Points:     []point{},
		Missing:    []dateRange{},
	}
	if record.Series == nil {
		return result
	}
	series = *record.Series
	result.UpdatedAt, result.Revision = &record.FetchedAt, &record.Revision
	result.Range = between(series.Start, series.End())
	for _, p := range metrics.Calculate(interval, series) {
		result.Points = append(result.Points, point{
			p.Date.Format(time.DateOnly), between(p.Start, p.End), p.Value, p.Average, p.YoY,
		})
	}
	for _, missing := range metrics.Missing(series) {
		result.Missing = append(result.Missing, between(missing.Start, missing.End))
	}
	return result
}

func between(start, end time.Time) dateRange {
	from, to := start.Format(time.DateOnly), end.Format(time.DateOnly)
	return dateRange{&from, &to}
}

// status는 화면에 보일 수집 상태다. 구독이 없어 쉬는 시계열은 오래돼도 지연이 아니다.
func status(provider string, record store.Record, now time.Time) string {
	if record.State == "" {
		return notCollected
	}
	if record.State != "READY" || !record.Subscribed || record.Series == nil {
		return record.State
	}
	today := interest.DateIn(now, interest.Seoul)
	// 네이버는 어제 값이 오늘 안에, Google은 받기로 한 주에서 일주일 안에 들어와야 한다.
	due := today.AddDate(0, 0, -2)
	if provider == interest.Google {
		due = collect.LatestGoogleDay(now).AddDate(0, 0, -store.Cadence(provider, record.LastUsedOn, today)-6)
	}
	if record.Series.End().Before(due) {
		return "DELAYED"
	}
	return record.State
}
