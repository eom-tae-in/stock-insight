//go:build integration

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
)

// 공급원의 응답 모양을 흉내 낸다. 칸 이름과 거래 정지일의 0은 실제 응답을 따른 것이고 값은 대부분 지어냈다.
type fakeFSC struct {
	stocks, etfs, etns, indexes map[string][]map[string]string // 날짜마다
	broken                      map[string]bool                // 500을 주는 날
	pageLimit                   int                            // 한 번에 주는 줄 수를 줄인다
	calls                       atomic.Int32                   // 네 API를 한꺼번에 부른다
	rejects                     bool
}

type row struct {
	code, name, market   string
	close, change        int
	volume, shares       int
	halted, noShareCount bool
}

func (r row) fields(date string) map[string]string {
	open := strconv.Itoa(r.close)
	if r.halted {
		open = "0"
	}
	fields := map[string]string{
		"basDt": date, "srtnCd": r.code, "isinCd": "KR7" + r.code, "itmsNm": r.name, "mrktCtg": r.market,
		"clpr": strconv.Itoa(r.close), "vs": strconv.Itoa(r.change), "fltRt": "0", "mkp": open, "hipr": open, "lopr": open,
		"trqu": strconv.Itoa(r.volume), "trPrc": strconv.Itoa(r.close * r.volume),
		"mrktTotAmt": strconv.Itoa(r.close * r.shares),
	}
	if !r.noShareCount {
		fields["lstgStCnt"] = strconv.Itoa(r.shares)
	}
	return fields
}

func newFakeFSC() *fakeFSC {
	return &fakeFSC{
		stocks: map[string][]map[string]string{}, etfs: map[string][]map[string]string{},
		etns: map[string][]map[string]string{}, indexes: map[string][]map[string]string{}, broken: map[string]bool{},
		pageLimit: 1000,
	}
}

func (f *fakeFSC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	query := r.URL.Query()
	if f.rejects || query.Get("serviceKey") != "secret-key" {
		_, _ = fmt.Fprint(w, `<OpenAPI_ServiceResponse><cmmMsgHeader><errMsg>SERVICE ERROR</errMsg>`+
			`<returnAuthMsg>SERVICE_KEY_IS_NOT_REGISTERED_ERROR</returnAuthMsg><returnReasonCode>30</returnReasonCode>`+
			`</cmmMsgHeader></OpenAPI_ServiceResponse>`)
		return
	}
	date := query.Get("basDt")
	if f.broken[date] {
		http.Error(w, "Unexpected error", http.StatusInternalServerError)
		return
	}
	source := map[string]map[string][]map[string]string{
		"/GetStockSecuritiesInfoService_V3/getStockPriceInfo_V3": f.stocks,
		"/GetSecuritiesProductInfoService_V3/getETFPriceInfo_V3": f.etfs,
		"/GetSecuritiesProductInfoService_V3/getETNPriceInfo_V3": f.etns,
		"/GetMarketIndexInfoService_V3/getStockMarketIndex_V3":   f.indexes,
	}[r.URL.Path]
	if source == nil {
		http.NotFound(w, r)
		return
	}
	all := source[date]
	size, _ := strconv.Atoi(query.Get("numOfRows"))
	page, _ := strconv.Atoi(query.Get("pageNo"))
	size = min(size, f.pageLimit)
	start := min((page-1)*size, len(all))
	var items any = ""
	if part := all[start:min(start+size, len(all))]; len(part) > 0 {
		items = map[string]any{"item": part}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"response": map[string]any{
		"header": map[string]string{"resultCode": "00", "resultMsg": "NORMAL SERVICE."},
		"body":   map[string]any{"numOfRows": size, "pageNo": page, "totalCount": len(all), "items": items},
	}})
}

// fakeYahoo는 이미 분할을 반영한 가격을 준다.
type fakeYahoo struct {
	series map[string]*yahooSeries
	status int // 0이 아니면 이것만 준다
	froms  []time.Time
	// 가격에는 분할을 반영했지만 분할 기록은 아직 주지 않는다
	hideSplits bool
}

type yahooSeries struct {
	days   []time.Time
	closes []float64
	splits map[time.Time][2]float64 // 분자, 분모
}

func openAt(date time.Time) int64 {
	return time.Date(date.Year(), date.Month(), date.Day(), 9, 30, 0, 0, market.NewYork).Unix()
}

func (f *fakeYahoo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if f.status != 0 {
		http.Error(w, "Too Many Requests", f.status)
		return
	}
	series := f.series[strings.TrimPrefix(r.URL.Path, "/v8/finance/chart/")]
	if series == nil {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"chart":{"result":null,"error":{"code":"Not Found","description":"No data found, symbol may be delisted"}}}`)
		return
	}
	from, _ := strconv.ParseInt(r.URL.Query().Get("period1"), 10, 64)
	to, _ := strconv.ParseInt(r.URL.Query().Get("period2"), 10, 64)
	f.froms = append(f.froms, time.Unix(from, 0).UTC())
	var stamps []int64
	var closes, volumes []*float64
	for i, day := range series.days {
		at := openAt(day)
		if at < from || at > to {
			continue
		}
		price, volume := series.closes[i], 1000.0
		for date, ratio := range series.splits {
			// 아직 오지 않은 분할은 반영되지 않은 값을 준다.
			if date.After(day) && openAt(date) <= to {
				price *= ratio[1] / ratio[0]
				volume *= ratio[0] / ratio[1]
			}
		}
		stamps = append(stamps, at)
		closes, volumes = append(closes, &price), append(volumes, &volume)
	}
	splits := map[string]any{}
	for date, ratio := range series.splits {
		if at := openAt(date); at >= from && at <= to && !f.hideSplits {
			splits[strconv.FormatInt(at, 10)] = map[string]any{
				"date": at, "numerator": ratio[0], "denominator": ratio[1], "splitRatio": fmt.Sprintf("%g:%g", ratio[0], ratio[1]),
			}
		}
	}
	result := map[string]any{
		"meta":       map[string]any{"currency": "USD", "exchangeTimezoneName": "America/New_York"},
		"timestamp":  stamps,
		"indicators": map[string]any{"quote": []any{map[string]any{"open": closes, "high": closes, "low": closes, "close": closes, "volume": volumes}}},
	}
	if len(stamps) == 0 {
		delete(result, "timestamp")
		result["indicators"] = map[string]any{"quote": []any{map[string]any{}}}
	}
	if len(splits) > 0 {
		result["events"] = map[string]any{"splits": splits}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"chart": map[string]any{"result": []any{result}, "error": nil}})
}

func serve(t *testing.T, handler http.Handler) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}
