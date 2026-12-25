// Package source는 계산에 쓸 시계열을 market-data와 trend-data에서 받는다.
package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/relation"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/tracing"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

const maxBodySize = 64 << 20

// ErrNotFound는 두 서비스가 모르는 시계열이나 종목이다.
var ErrNotFound = errors.New("없는 시계열이다")

// Client는 두 서비스를 서비스 토큰으로 부른다.
type Client struct {
	MarketData, TrendData string
	HTTP                  *http.Client
}

// NewHTTPClient는 auth에서 받은 서비스 토큰을 붙이는 클라이언트를 만든다.
func NewHTTPClient(ctx context.Context, tokenURL, secret string) *http.Client {
	base := &http.Client{Timeout: 30 * time.Second, Transport: tracing.Transport()}
	config := clientcredentials.Config{
		ClientID:     "insight",
		ClientSecret: secret,
		TokenURL:     tokenURL,
		Scopes:       []string{"internal"},
		AuthStyle:    oauth2.AuthStyleInHeader,
	}
	client := config.Client(context.WithValue(ctx, oauth2.HTTPClient, base))
	client.Timeout = base.Timeout
	return client
}

// IsInterest는 관심도의 키인지다. 키에서 읽어도 되는 것은 첫 | 앞의 종류뿐이다.
func IsInterest(key string) bool {
	return strings.HasPrefix(key, "naver|") || strings.HasPrefix(key, "google|")
}

// IsStock은 종목의 키인지다. 지수는 아니다.
func IsStock(key string) bool {
	return strings.HasPrefix(key, "KR|") || strings.HasPrefix(key, "US|")
}

// Unit은 이 관심도를 비교하는 단위다. Google은 주 값만 있다.
func Unit(interestKey string) relation.Unit {
	if strings.HasPrefix(interestKey, "google|") {
		return relation.Week
	}
	return relation.Day
}

// Series는 시계열 하나의 상태와 값이다.
type Series struct {
	SeriesKey string
	State     string
	relation.Weekly
}

// Coming은 아직 값이 없지만 곧 들어올 시계열인지다.
func (s *Series) Coming() bool {
	return s.Value.Empty() && (s.State == "QUEUED" || s.State == "COLLECTING")
}

type answer struct {
	Series []struct {
		SeriesKey string `json:"series_key"`
		State     string `json:"state"`
		Points    []struct {
			Date    string   `json:"date"`
			Value   *float64 `json:"value"`
			Close   *float64 `json:"close"`
			Average *float64 `json:"average"`
			YoY     *float64 `json:"yoy_percent"`
		} `json:"points"`
	} `json:"series"`
}

// Interest는 관심도를 keys의 순서대로 준다. 20개까지다.
func (c *Client) Interest(ctx context.Context, unit relation.Unit, keys ...string) ([]*Series, error) {
	return c.series(ctx, c.TrendData+"/api/v1/interest-series", unit, interval(unit), keys)
}

// Prices는 화면용 종가를 keys의 순서대로 준다. 20개까지다.
func (c *Client) Prices(ctx context.Context, unit relation.Unit, keys ...string) ([]*Series, error) {
	return c.series(ctx, c.MarketData+"/api/v1/price-series", unit, interval(unit), keys)
}

func interval(unit relation.Unit) string {
	if unit == relation.Week {
		return "week"
	}
	return "day"
}

func (c *Client) series(
	ctx context.Context, address string, unit relation.Unit, interval string, keys []string,
) ([]*Series, error) {
	var body answer
	if err := c.get(ctx, address, url.Values{"keys": keys, "interval": {interval}}, &body); err != nil {
		return nil, err
	}
	if len(body.Series) != len(keys) {
		return nil, fmt.Errorf("시계열 %d개를 물었는데 %d개가 왔다", len(keys), len(body.Series))
	}
	result := make([]*Series, len(keys))
	for i, series := range body.Series {
		values := make([]relation.Point, len(series.Points))
		averages, yoy := make([]relation.Point, len(series.Points)), make([]relation.Point, len(series.Points))
		for j, point := range series.Points {
			date, err := time.Parse(time.DateOnly, point.Date)
			if err != nil {
				return nil, err
			}
			value := point.Value
			if value == nil {
				value = point.Close
			}
			values[j] = relation.Point{Date: date, Value: orNaN(value)}
			averages[j] = relation.Point{Date: date, Value: orNaN(point.Average)}
			yoy[j] = relation.Point{Date: date, Value: orNaN(point.YoY)}
		}
		result[i] = &Series{series.SeriesKey, series.State, relation.Weekly{
			Value:   relation.NewLine(unit, values),
			Average: relation.NewLine(unit, averages),
			YoY:     relation.NewLine(unit, yoy),
		}}
	}
	return result, nil
}

func orNaN(value *float64) float64 {
	if value == nil {
		return math.NaN()
	}
	return *value
}

// Stock은 종목 하나의 정보다.
type Stock struct {
	SeriesKey           string   `json:"series_key"`
	Ticker              string   `json:"ticker"`
	Name                string   `json:"name"`
	Country             string   `json:"country"`
	Market              string   `json:"market"`
	ProductType         string   `json:"product_type"`
	Leveraged           bool     `json:"leveraged"`
	MarketCap           *float64 `json:"market_cap"`
	AverageTradingValue *float64 `json:"average_trading_value"`
}

// 시장 영향을 빼는 데 쓰는 지수(ADR-0030).
const (
	kospi  = "INDEX|KOSPI"
	kosdaq = "INDEX|KOSDAQ"
	sp500  = "INDEX|SP500"
	nasdaq = "INDEX|NASDAQ"
)

// Benchmarks는 그 나라의 종목에 쓰는 지수를 모두 준다.
func Benchmarks(country string) []string {
	if country == "KR" {
		return []string{kospi, kosdaq}
	}
	return []string{sp500, nasdaq}
}

// Benchmark는 이 종목과 비교할 지수의 키다. ETF와 ETN은 어디에 상장했는지가 내용과 무관해 나라의 대표 지수를 쓴다.
func (s *Stock) Benchmark() string {
	switch {
	case s.Country == "KR" && s.Market == "KOSDAQ" && s.ProductType == "STOCK":
		return kosdaq
	case s.Country == "KR":
		return kospi
	case s.Market == "NASDAQ" && s.ProductType == "STOCK":
		return nasdaq
	}
	return sp500
}

// Stock은 종목 하나를 찾는다. 없으면 ErrNotFound다.
func (c *Client) Stock(ctx context.Context, key string) (*Stock, error) {
	found, err := c.Stocks(ctx, key)
	if err != nil {
		return nil, err
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	return &found[0], nil
}

func (c *Client) get(ctx context.Context, address string, query url.Values, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	return c.send(request, http.StatusOK, target)
}

// statusError는 두 서비스가 거절한 응답이다.
type statusError struct {
	path   string
	status int
}

func (e *statusError) Error() string { return fmt.Sprintf("%s: HTTP %d", e.path, e.status) }

func (e *statusError) Is(target error) bool {
	return target == ErrNotFound && e.status == http.StatusNotFound
}

func (c *Client) send(request *http.Request, want int, target any) error {
	response, err := c.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close() //nolint:errcheck // 읽기만 했다
	if response.StatusCode != want {
		return &statusError{request.URL.Path, response.StatusCode}
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxBodySize)).Decode(target)
}
