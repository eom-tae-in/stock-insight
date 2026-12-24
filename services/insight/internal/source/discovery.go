package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/relation"
)

// 찾기에서 구분해야 하는 거절이다.
var (
	// ErrRejected는 trend-data가 검색어로 쓸 수 없다고 한 말이다.
	ErrRejected = errors.New("검색어로 쓸 수 없다")
	// ErrRevisionChanged는 종가를 나눠 받는 사이에 새 판이 나온 것이다.
	ErrRevisionChanged = errors.New("종가의 판이 바뀌었다")
)

// InterestKey는 관심도 시계열의 키와 상태다.
type InterestKey struct {
	SeriesKey string `json:"series_key"`
	Keyword   string `json:"keyword"`
	State     string `json:"state"`
}

// ResolveKeyword는 네이버 검색어를 전체 조건의 시계열 키로 바꾼다. 쓸 수 없는 말이면 ErrRejected다.
func (c *Client) ResolveKeyword(ctx context.Context, keyword string) (*InterestKey, error) {
	var key InterestKey
	err := c.get(ctx, c.TrendData+"/api/v1/interest-keys", url.Values{"provider": {"NAVER"}, "keyword": {keyword}}, &key)
	if statusOf(err) == http.StatusBadRequest {
		return nil, ErrRejected
	}
	return &key, err
}

// InterestKeys는 관심도의 검색어와 상태다. trend-data가 모르는 모양의 키는 빠진다.
func (c *Client) InterestKeys(ctx context.Context, keys ...string) ([]InterestKey, error) {
	var body struct {
		Items []InterestKey `json:"items"`
	}
	err := c.get(ctx, c.TrendData+"/api/v1/internal/interest-keys", url.Values{"keys": keys}, &body)
	return body.Items, err
}

// States는 시계열의 수집 상태다. keys는 모두 관심도이거나 모두 종목이고, 종목은 20개까지다.
func (c *Client) States(ctx context.Context, keys ...string) (map[string]string, error) {
	states := map[string]string{}
	if len(keys) == 0 {
		return states, nil
	}
	if IsInterest(keys[0]) {
		items, err := c.InterestKeys(ctx, keys...)
		for _, item := range items {
			states[item.SeriesKey] = item.State
		}
		return states, err
	}
	// 종목의 상태만 묻는 주소가 없어 가장 짧은 월 값을 받는다.
	series, err := c.series(ctx, c.MarketData+"/api/v1/price-series", relation.Day, "month", keys)
	for _, item := range series {
		states[item.SeriesKey] = item.State
	}
	return states, err
}

// Collect는 아직 없는 시계열을 찾기의 몫으로 수집하게 한다. keys는 모두 관심도이거나 모두 종목이고, 30개까지다.
func (c *Client) Collect(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	address := c.MarketData
	if IsInterest(keys[0]) {
		address = c.TrendData
	}
	content, err := json.Marshal(map[string]any{"series_keys": keys, "purpose": "DISCOVERY"})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, address+"/api/v1/internal/collections", bytes.NewReader(content))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	return c.send(request, http.StatusAccepted, &struct{}{})
}

// Stocks는 종목의 정보다. 없는 키는 빠진다. 100개까지다.
func (c *Client) Stocks(ctx context.Context, keys ...string) ([]Stock, error) {
	var body struct {
		Items []Stock `json:"items"`
	}
	err := c.get(ctx, c.MarketData+"/api/v1/internal/stocks", url.Values{"keys": keys}, &body)
	return body.Items, err
}

// Listed는 한 나라에 상장된 종목 전부다.
func (c *Client) Listed(ctx context.Context, country string) ([]Stock, error) {
	var all []Stock
	query := url.Values{"country": {country}, "limit": {"1000"}}
	for {
		var page struct {
			Items []Stock `json:"items"`
			Next  *string `json:"next_cursor"`
		}
		if err := c.get(ctx, c.MarketData+"/api/v1/internal/stocks", query, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Items...)
		if page.Next == nil {
			return all, nil
		}
		query.Set("cursor", *page.Next)
	}
}

// Closings는 국내 종목의 일별 종가 한 쪽이다.
type Closings struct {
	Revision int64 `json:"revision"`
	Items    []struct {
		SeriesKey string    `json:"series_key"`
		Dates     []string  `json:"dates"`
		Closes    []float64 `json:"closes"`
	} `json:"items"`
	Next *string `json:"next_cursor"`
}

// ClosingPrices는 국내 전 종목의 종가를 나눠 준다. revision이 0이 아닌데 지금 판과 다르면 ErrRevisionChanged다.
func (c *Client) ClosingPrices(ctx context.Context, revision int64, cursor *string, limit int) (*Closings, error) {
	query := url.Values{"country": {"KR"}, "limit": {strconv.Itoa(limit)}}
	if revision != 0 {
		query.Set("revision", strconv.FormatInt(revision, 10))
	}
	if cursor != nil {
		query.Set("cursor", *cursor)
	}
	var page Closings
	err := c.get(ctx, c.MarketData+"/api/v1/internal/closing-prices", query, &page)
	if statusOf(err) == http.StatusConflict {
		return nil, ErrRevisionChanged
	}
	return &page, err
}

func statusOf(err error) int {
	var refused *statusError
	if errors.As(err, &refused) {
		return refused.status
	}
	return 0
}
