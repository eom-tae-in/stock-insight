// Package yahoo는 Yahoo의 차트 API에서 미국 종목과 지수의 일별 가격을 받는다.
//
// 공식 API가 아니라 언제든 막히거나 모양이 바뀔 수 있다(ADR-0007). Yahoo의 가격과 거래량은
// 이미 분할을 반영한 값이라, 그날 실제로 거래된 값으로 되돌려 준다.
package yahoo

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
)

// DefaultBaseURL은 Yahoo 차트 API의 주소다.
const DefaultBaseURL = "https://query1.finance.yahoo.com"

const (
	maxBodySize = 32 << 20
	// 정규장이 끝나도 그날 값이 조금 더 바뀐다. 이 시각(뉴욕) 전에는 그날을 받지 않는다.
	settledHour = 18
)

// Client는 Yahoo를 부른다. 부르는 간격은 쓰는 쪽이 지킨다.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	Now     func() time.Time
}

// History는 한 종목의 가격과 분할이다. Bars는 날짜순이고 분할을 되돌린 실제 거래가다.
type History struct {
	Bars   []market.Bar
	Splits []market.Split
}

type chart struct {
	Chart struct {
		Result []struct {
			Timestamp []int64 `json:"timestamp"`
			Events    struct {
				Splits map[string]struct {
					Date        int64   `json:"date"`
					Numerator   float64 `json:"numerator"`
					Denominator float64 `json:"denominator"`
				} `json:"splits"`
			} `json:"events"`
			Indicators struct {
				Quote []struct {
					Open, High, Low, Close, Volume []*float64
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
	} `json:"chart"`
}

// Settled는 지금 받을 수 있는 마지막 뉴욕 날짜다. 휴장일일 수 있다.
func Settled(now time.Time) time.Time {
	date := market.DateIn(now, market.NewYork)
	if now.In(market.NewYork).Hour() < settledHour {
		date = date.AddDate(0, 0, -1)
	}
	return date
}

// Fetch는 from부터 지금까지를 받는다. ignored는 관리자가 취소한 분할의 날짜로, 없던 것으로 본다.
func (c *Client) Fetch(ctx context.Context, symbol string, from time.Time, ignored []time.Time) (*History, error) {
	now := c.Now()
	query := url.Values{
		"period1":  {strconv.FormatInt(from.Unix(), 10)},
		"period2":  {strconv.FormatInt(now.Unix(), 10)},
		"interval": {"1d"},
		"events":   {"split"},
	}
	address := c.BaseURL + "/v8/finance/chart/" + url.PathEscape(symbol) + "?" + query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Mozilla/5.0")
	request.Header.Set("Accept", "application/json")
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close() //nolint:errcheck // 읽기만 했다
	content, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
	if err != nil {
		return nil, err
	}
	switch response.StatusCode {
	case http.StatusOK, http.StatusNotFound, http.StatusBadRequest:
	case http.StatusTooManyRequests, http.StatusUnauthorized, http.StatusForbidden, 999:
		return nil, fmt.Errorf("%w (HTTP %d)", market.ErrBlocked, response.StatusCode)
	default:
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}
	return parse(content, response.StatusCode, Settled(now), ignored)
}

func parse(content []byte, status int, settled time.Time, ignored []time.Time) (*History, error) {
	var parsed chart
	if err := json.Unmarshal(content, &parsed); err != nil {
		return nil, fmt.Errorf("HTTP %d, JSON이 아니다: %w", status, err)
	}
	if failure := parsed.Chart.Error; failure != nil {
		if failure.Code == "Not Found" {
			return nil, market.ErrUnknownSymbol
		}
		return nil, fmt.Errorf("%s: %s", failure.Code, failure.Description)
	}
	if status != http.StatusOK || len(parsed.Chart.Result) != 1 || len(parsed.Chart.Result[0].Indicators.Quote) != 1 {
		return nil, fmt.Errorf("HTTP %d, 응답에 가격이 없다", status)
	}
	result := parsed.Chart.Result[0]
	history := &History{}
	// 장중에 받으면 그날의 분할은 아직 기록하지 않지만, 지난 가격에는 이미 반영돼 있어 함께 되돌린다.
	var reflected []market.Split
	for _, split := range result.Events.Splits {
		date := market.DateIn(time.Unix(split.Date, 0), market.NewYork)
		if split.Numerator <= 0 || split.Denominator <= 0 {
			return nil, fmt.Errorf("%s 분할 비율이 잘못됐다", date.Format(time.DateOnly))
		}
		if slices.ContainsFunc(ignored, date.Equal) {
			continue
		}
		received := market.Split{Date: date, From: split.Denominator, To: split.Numerator}
		reflected = append(reflected, received)
		if !date.After(settled) {
			history.Splits = append(history.Splits, received)
		}
	}
	slices.SortFunc(history.Splits, func(a, b market.Split) int { return a.Date.Compare(b.Date) })

	quote := result.Indicators.Quote[0]
	count := len(result.Timestamp)
	for _, values := range [][]*float64{quote.Open, quote.High, quote.Low, quote.Close, quote.Volume} {
		if len(values) != count {
			return nil, errors.New("날짜와 가격의 개수가 다르다")
		}
	}
	byDate := map[time.Time]market.Bar{}
	for i, timestamp := range result.Timestamp {
		date := market.DateIn(time.Unix(timestamp, 0), market.NewYork)
		if date.After(settled) || quote.Open[i] == nil || quote.High[i] == nil || quote.Low[i] == nil || quote.Close[i] == nil {
			continue
		}
		factor := 1.0
		for _, split := range reflected {
			if split.Date.After(date) {
				factor *= split.To / split.From
			}
		}
		volume := 0.0
		if quote.Volume[i] != nil {
			volume = *quote.Volume[i]
		}
		bar := market.Bar{
			Date:   date,
			Open:   market.Round4(*quote.Open[i] * factor),
			High:   market.Round4(*quote.High[i] * factor),
			Low:    market.Round4(*quote.Low[i] * factor),
			Close:  market.Round4(*quote.Close[i] * factor),
			Volume: market.Round4(volume / factor),
		}
		if bar.Open <= 0 || bar.High <= 0 || bar.Low <= 0 || bar.Close <= 0 {
			return nil, fmt.Errorf("%s 가격이 0보다 크지 않다", date.Format(time.DateOnly))
		}
		value := bar.Close * bar.Volume
		bar.TradingValue = &value
		byDate[date] = bar // 같은 날이 두 번 오면 뒤의 것이 최신이다
	}
	for _, bar := range byDate {
		history.Bars = append(history.Bars, bar)
	}
	slices.SortFunc(history.Bars, func(a, b market.Bar) int { return cmp.Compare(a.Date.Unix(), b.Date.Unix()) })
	return history, nil
}
