// Package fsc는 공공데이터포털의 금융위원회 시세를 하루치씩 받는다.
//
// 주식, ETF, ETN, 지수가 서로 다른 API다. 기준일의 데이터는 다음 영업일 오후 1시 이후에 들어온다.
package fsc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"golang.org/x/sync/errgroup"
)

// DefaultBaseURL은 금융위원회 API의 주소다.
const DefaultBaseURL = "https://apis.data.go.kr/1160100"

// FirstDay는 공급원이 데이터를 주기 시작하는 날이다.
var FirstDay = market.Date(2020, 1, 2)

const (
	stockPath = "/GetStockSecuritiesInfoService_V3/getStockPriceInfo_V3"
	etfPath   = "/GetSecuritiesProductInfoService_V3/getETFPriceInfo_V3"
	etnPath   = "/GetSecuritiesProductInfoService_V3/getETNPriceInfo_V3"
	indexPath = "/GetMarketIndexInfoService_V3/getStockMarketIndex_V3"

	pageSize    = 5000
	maxPages    = 100
	maxBodySize = 64 << 20
)

// 우리가 쓰는 지수. 공급원의 idxNm과 같다.
var indexNames = []string{"코스피", "코스닥"}

// Client는 인증키 하나로 네 API를 부른다.
type Client struct {
	BaseURL string
	// Key는 포털이 주는 "일반 인증키(Decoding)"다.
	Key  string
	HTTP *http.Client
}

// Quote는 한 종목의 하루다.
type Quote struct {
	Instrument market.Instrument
	Bar        market.Bar
}

// Day는 그날의 전 종목과 지수다. 지수의 Instrument에는 SourceSymbol만 있다.
type Day struct {
	Date    time.Time
	Stocks  []Quote
	Indexes []Quote
}

// Fetch는 하루치를 받는다. 네 가지가 모두 들어오기 전이면 nil이다.
func (c *Client) Fetch(ctx context.Context, date time.Time) (*Day, error) {
	stocks, err := c.list(ctx, stockPath, date)
	if err != nil || len(stocks) == 0 {
		return nil, err
	}
	var etfs, etns, indexes []item
	group, ctx := errgroup.WithContext(ctx)
	for path, target := range map[string]*[]item{etfPath: &etfs, etnPath: &etns, indexPath: &indexes} {
		group.Go(func() (err error) {
			*target, err = c.list(ctx, path, date)
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	if len(etfs) == 0 || len(etns) == 0 || len(indexes) == 0 {
		return nil, nil
	}

	day := &Day{Date: date}
	for _, group := range []struct {
		kind  string
		items []item
	}{{market.Stock, stocks}, {market.ETF, etfs}, {market.ETN, etns}} {
		for _, it := range group.items {
			quote, ok, err := it.quote(group.kind, date)
			if err != nil {
				return nil, err
			}
			if ok {
				day.Stocks = append(day.Stocks, quote)
			}
		}
	}
	for _, name := range indexNames {
		quote, err := findIndex(indexes, name, date)
		if err != nil {
			return nil, err
		}
		day.Indexes = append(day.Indexes, quote)
	}
	return day, nil
}

// item은 네 API가 함께 쓰는 응답 칸이다. 숫자도 문자열로 온다.
type item struct {
	Date         string `json:"basDt"`
	Code         string `json:"srtnCd"`
	Name         string `json:"itmsNm"`
	IndexName    string `json:"idxNm"`
	Market       string `json:"mrktCtg"`
	Open         number `json:"mkp"`
	High         number `json:"hipr"`
	Low          number `json:"lopr"`
	Close        number `json:"clpr"`
	Change       number `json:"vs"`
	Volume       number `json:"trqu"`
	TradingValue number `json:"trPrc"`
	MarketCap    number `json:"mrktTotAmt"`
	ListedShares number `json:"lstgStCnt"`
}

func (it item) quote(kind string, date time.Time) (Quote, bool, error) {
	exchange := "KOSPI" // ETF와 ETN은 모두 유가증권시장에 있다
	if kind == market.Stock {
		exchange = it.Market
		if exchange != "KOSPI" && exchange != "KOSDAQ" {
			return Quote{}, false, nil // 코넥스
		}
	}
	if it.Code == "" || it.Name == "" {
		return Quote{}, false, fmt.Errorf("%s 응답에 종목 코드나 이름이 없다", kind)
	}
	bar, err := it.bar(date)
	if err != nil {
		return Quote{}, false, fmt.Errorf("%s: %w", it.Code, err)
	}
	return Quote{
		Instrument: market.Instrument{
			SeriesKey:    "KR|" + it.Code,
			Kind:         kind,
			Ticker:       it.Code,
			Name:         it.Name,
			SourceSymbol: it.Code,
			Market:       exchange,
			Leveraged:    kind != market.Stock && leveraged.MatchString(it.Name),
			MarketCap:    it.MarketCap.value,
		},
		Bar: bar,
	}, true, nil
}

var leveraged = regexp.MustCompile(`(?i)레버리지|인버스|곱버스|(?:^|[^0-9.])[23]X`)

// bar는 거래가 없던 날을 구분한다. 그날은 시가, 고가, 저가가 0이고 종가는 멈추기 전 값이다.
func (it item) bar(date time.Time) (market.Bar, error) {
	if it.Date != date.Format("20060102") {
		return market.Bar{}, fmt.Errorf("%s을 물었는데 %q가 왔다", date.Format(time.DateOnly), it.Date)
	}
	if it.Close.value == nil || *it.Close.value <= 0 {
		return market.Bar{}, errors.New("종가가 없다")
	}
	bar := market.Bar{
		Date:         date,
		Close:        *it.Close.value,
		Volume:       it.Volume.orZero(),
		TradingValue: it.TradingValue.value,
		Change:       it.Change.value,
		ListedShares: it.ListedShares.value,
	}
	bar.Open, bar.High, bar.Low = it.Open.orZero(), it.High.orZero(), it.Low.orZero()
	bar.Halted = bar.Open <= 0 || bar.High <= 0 || bar.Low <= 0
	return bar, nil
}

func findIndex(items []item, name string, date time.Time) (Quote, error) {
	for _, it := range items {
		if it.IndexName == name {
			bar, err := it.bar(date)
			if err == nil && bar.Halted {
				err = errors.New("시가가 없다")
			}
			if err != nil {
				return Quote{}, fmt.Errorf("지수 %s: %w", name, err)
			}
			return Quote{Instrument: market.Instrument{Kind: market.Index, SourceSymbol: name}, Bar: bar}, nil
		}
	}
	return Quote{}, fmt.Errorf("응답에 지수 %s가 없다. 이름이 바뀌었는지 확인한다", name)
}

// list는 그날의 줄을 모두 받는다. 공급원이 한 번에 주는 줄 수를 줄여도 totalCount까지 이어 받는다.
func (c *Client) list(ctx context.Context, path string, date time.Time) ([]item, error) {
	var items []item
	for page := 1; page <= maxPages; page++ {
		body, err := c.get(ctx, path, url.Values{
			"serviceKey": {c.Key},
			"resultType": {"json"},
			"numOfRows":  {strconv.Itoa(pageSize)},
			"pageNo":     {strconv.Itoa(page)},
			"basDt":      {date.Format("20060102")},
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		items = append(items, body.Items...)
		if len(items) == body.TotalCount {
			return items, nil
		}
		if len(body.Items) == 0 || len(items) > body.TotalCount {
			return nil, fmt.Errorf("%s: %d줄이라고 했는데 %d줄이 왔다", path, body.TotalCount, len(items))
		}
	}
	return nil, fmt.Errorf("%s: 쪽이 너무 많다", path)
}

type body struct {
	TotalCount int
	Items      []item
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (body, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return body{}, errors.New("주소가 잘못됐다")
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return body{}, market.Redact(err)
	}
	defer response.Body.Close() //nolint:errcheck // 읽기만 했다
	content, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
	if err != nil {
		return body{}, market.Redact(err)
	}
	return parse(response.StatusCode, content)
}

// 200으로 오는 오류는 XML이고 코드가 들어 있다.
var reasonCode = regexp.MustCompile(`<returnReasonCode>\s*(\d+)\s*</returnReasonCode>`)

func parse(status int, content []byte) (body, error) {
	code := ""
	if match := reasonCode.FindSubmatch(content); match != nil {
		code = strings.TrimLeft(string(match[1]), "0")
	}
	switch {
	case code == "22" || status == http.StatusTooManyRequests:
		return body{}, market.ErrBlocked
	case code == "20" || code == "30" || code == "31" ||
		status == http.StatusUnauthorized || status == http.StatusForbidden:
		return body{}, fmt.Errorf("%w (HTTP %d, code %q)", market.ErrRejected, status, code)
	case code != "" || status != http.StatusOK:
		return body{}, fmt.Errorf("HTTP %d, code %q", status, code)
	}

	var envelope struct {
		Response struct {
			Header struct {
				Code    string `json:"resultCode"`
				Message string `json:"resultMsg"`
			} `json:"header"`
			Body *struct {
				TotalCount number          `json:"totalCount"`
				Items      json.RawMessage `json:"items"`
			} `json:"body"`
		} `json:"response"`
	}
	if err := json.Unmarshal(content, &envelope); err != nil {
		return body{}, fmt.Errorf("JSON이 아니다: %w", err)
	}
	header, received := envelope.Response.Header, envelope.Response.Body
	if header.Code != "00" {
		return body{}, fmt.Errorf("resultCode %q %s", header.Code, header.Message)
	}
	if received == nil || received.TotalCount.value == nil {
		return body{}, errors.New("totalCount가 없다")
	}
	result := body{TotalCount: int(*received.TotalCount.value)}
	// 줄이 없으면 items가 빈 문자열로 오기도 한다.
	if raw := bytes.TrimSpace(received.Items); len(raw) > 0 && raw[0] == '{' {
		var items struct {
			Item []item `json:"item"`
		}
		if err := json.Unmarshal(raw, &items); err != nil {
			return body{}, fmt.Errorf("items를 읽지 못했다: %w", err)
		}
		result.Items = items.Item
	}
	return result, nil
}

// number는 숫자, 숫자로 된 문자열, 빈 문자열을 모두 받는다.
type number struct{ value *float64 }

func (n *number) UnmarshalJSON(content []byte) error {
	text := strings.TrimSpace(strings.Trim(string(content), `"`))
	if text == "" || text == "null" || text == "-" {
		n.value = nil
		return nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return fmt.Errorf("숫자가 아니다: %q", text)
	}
	n.value = &value
	return nil
}

func (n number) orZero() float64 {
	if n.value == nil {
		return 0
	}
	return *n.value
}
