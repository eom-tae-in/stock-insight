//go:build integration

package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/collect"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/fsc"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/nasdaq"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/store"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/yahoo"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// 2020년 1월 2일부터 17일까지의 국내 시장. 8일은 쉬었고 20일(월) 오후에 17일까지 들어와 있다.
var krNow = time.Date(2020, 1, 20, 14, 0, 0, 0, market.Seoul)

func krMarket() *fakeFSC {
	fake := newFakeFSC()
	fake.pageLimit = 3 // 여러 쪽으로 나눠 받는 것도 확인한다
	for day := market.Date(2020, 1, 2); day.Before(market.Date(2020, 1, 18)); day = day.AddDate(0, 0, 1) {
		d := day.Day()
		if !market.IsWeekday(day) || d == 8 {
			continue
		}
		date := day.Format("20060102")
		// 카카오의 2021년 1:5 분할과 같은 숫자다. 기준가는 111,600원을 호가 단위로 올린 112,000원이었다.
		kakao := row{code: "035720", name: "카카오", market: "KOSPI", close: 558000, volume: 100, shares: 88761861}
		switch {
		case d == 13:
			kakao.halted, kakao.volume = true, 0
		case d == 14:
			kakao.close, kakao.change, kakao.volume, kakao.shares = 120500, 8500, 500, 443809305
		case d > 14:
			kakao.close, kakao.volume, kakao.shares = 120500, 500, 443809305
		}
		// 무상증자 권리락. 주식 수는 나중에 바뀐다.
		rights := row{code: "000001", name: "권리락", market: "KOSDAQ", close: 10000, volume: 10, shares: 1000}
		if d == 9 {
			rights.close, rights.change = 8100, 100
		} else if d > 9 {
			rights.close = 8100
		}
		// 인적 분할. 주식 수의 비율과 기준가가 맞지 않는다.
		spinOff := row{code: "000002", name: "인적분할", market: "KOSPI", close: 10000, volume: 10, shares: 1000}
		if d >= 10 {
			spinOff.close, spinOff.shares = 15000, 600
			if d == 10 {
				spinOff.change = 1000
			}
		}
		// 10주를 1주로 합쳤다. 단주 때문에 주식 수는 정확히 10분의 1이 아니다.
		merged := row{code: "000003", name: "병합", market: "KOSDAQ", close: 500, volume: 1000, shares: 1000007}
		if d >= 15 {
			merged.close, merged.volume, merged.shares = 5100, 100, 100000
			if d == 15 {
				merged.change = 100
			}
		}
		stocks := []row{
			kakao, rights, spinOff, merged,
			{code: "900001", name: "코넥스", market: "KONEX", close: 100, volume: 1, shares: 1},
		}
		if d < 7 {
			stocks = append(stocks, row{code: "000004", name: "상장폐지", market: "KOSDAQ", close: 100, volume: 1, shares: 1})
		}
		for _, stock := range stocks {
			fake.stocks[date] = append(fake.stocks[date], stock.fields(date))
		}
		etf := row{code: "069500", name: "KODEX 200", close: 40000, volume: 10, noShareCount: true}
		if d >= 9 {
			etf.close = 20000
			if d == 9 {
				etf.change = 0
			}
		}
		payout := row{code: "0000D0", name: "TIGER 미국 레버리지", close: 10000, volume: 10, noShareCount: true}
		if d == 10 {
			payout.change = 50 // 분배금만큼 기준가가 내려간 경우. 조정하지 않는다
		}
		fake.etfs[date] = []map[string]string{etf.fields(date), payout.fields(date)}
		fake.etns[date] = []map[string]string{row{code: "500001", name: "신한 인버스 2X ETN", close: 9000, volume: 1, noShareCount: true}.fields(date)}
		for _, name := range []string{"코스피", "코스닥", "코스피 200"} {
			index := row{name: name, close: 2000 + d, change: 1, volume: 5}.fields(date)
			index["idxNm"] = name
			fake.indexes[date] = append(fake.indexes[date], index)
		}
	}
	return fake
}

func krCollector(t *testing.T, db *pgxpool.Pool, fake *fakeFSC) *collect.Collector {
	collector := collect.New(&store.Store{DB: db})
	collector.Now = func() time.Time { return krNow }
	collector.FSC = &fsc.Client{BaseURL: serve(t, fake), Key: "secret-key", HTTP: http.DefaultClient}
	return collector
}

func testKR(t *testing.T, db *pgxpool.Pool) {
	fake := krMarket()
	collector := krCollector(t, db, fake)
	must(t, collector.CollectKR(t.Context()))

	expect(t, db, "SELECT string_agg(to_char(date, 'DD'), ' ' ORDER BY date) FROM market_days WHERE calendar = 'KR' AND state = 'CLOSED' AND date < '2021-01-01'", "08")
	expect(t, db, `SELECT string_agg(concat_ws(' ', i.ticker, to_char(s.date, 'DD'), s.kind, s.state, s.from_quantity || ':' || s.to_quantity), ', ' ORDER BY i.ticker)
		FROM splits s JOIN instruments i ON i.id = s.instrument_id`,
		"000001 09 RIGHTS APPLIED 1:1.25, 000002 10 UNKNOWN REVIEW 1:0.714286, 000003 15 SPLIT APPLIED 10:1, "+
			"035720 14 SPLIT APPLIED 1:5, 069500 09 SPLIT APPLIED 1:2")
	expect(t, db, "SELECT string_agg(ticker, ' ' ORDER BY ticker) FROM instruments WHERE calendar = 'KR' AND NOT listed", "000004")
	expect(t, db, "SELECT count(*)::text FROM instruments WHERE ticker = '900001'", "0")
	expect(t, db, "SELECT string_agg(ticker, ' ' ORDER BY ticker) FROM instruments WHERE leveraged", "0000D0 500001")

	// 가격은 나누고 거래량은 곱한다. 거래가 멈춘 13일은 화면용 가격에 없다.
	expect(t, db, prices("KR|035720"), "10 111600 500, 14 120500 500")
	expect(t, db, prices("KR|000001"), "10 8100 10, 13 8100 10, 14 8100 10")
	expect(t, db, prices("KR|000003"), "10 5000 100, 13 5000 100, 14 5000 100")
	expect(t, db, prices("KR|000002"), "10 15000 10, 13 15000 10, 14 15000 10")
	expect(t, db, prices("INDEX|KOSPI"), "10 2010 5, 13 2013 5, 14 2014 5")
	expect(t, db, "SELECT close::text FROM raw_prices r JOIN instruments i ON i.id = instrument_id WHERE series_key = 'KR|035720' AND date = '2020-01-10'", "558000")

	// 같은 날을 다시 받아도 줄이 늘지 않고 판도 그대로다.
	before := dump(t, db)
	for day := range fake.stocks {
		date, err := time.Parse("20060102", day)
		must(t, err)
		received, err := collector.FSC.Fetch(t.Context(), date)
		must(t, err)
		must(t, collector.Store.SaveDay(t.Context(), received, krNow))
	}
	if after := dump(t, db); after != before {
		t.Errorf("다시 받은 뒤 결과가 달라졌다\n전 %s\n후 %s", before, after)
	}

	// 더 받을 것이 없으면 공급원을 부르지 않는다. 최근에 쉰 날은 하루에 한 번만 다시 묻는다.
	calls := fake.calls.Load()
	must(t, collector.CollectKR(t.Context()))
	if fake.calls.Load() != calls {
		t.Errorf("받을 것이 없는데 %d번 불렀다", fake.calls.Load()-calls)
	}

	// 공급원이 값을 고치면 따라간다.
	date := market.Date(2020, 1, 17)
	fake.stocks["20200117"][0]["clpr"] = "121000"
	corrected, err := collector.FSC.Fetch(t.Context(), date)
	must(t, err)
	must(t, collector.Store.SaveDay(t.Context(), corrected, krNow))
	expect(t, db, "SELECT close::text FROM prices p JOIN instruments i ON i.id = instrument_id WHERE series_key = 'KR|035720' AND date = '2020-01-17'", "121000")

	// 분할을 취소하면 실제 거래가로 돌아가고, 다시 받아도 되살아나지 않는다.
	split := market.Date(2020, 1, 14)
	cancelSplit(t, collector.Store, "KR|035720", split)
	received, err := collector.FSC.Fetch(t.Context(), split)
	must(t, err)
	must(t, collector.Store.SaveDay(t.Context(), received, krNow))
	expect(t, db, prices("KR|035720"), "10 558000 100, 14 120500 500")
}

// 9일을 받지 못한 채 10일을 받으면 하루 사이의 등락을 분할로 보지 않고, 9일을 채운 뒤에는 처음부터 받은 것과 같다.
func testKRGap(t *testing.T, db *pgxpool.Pool) {
	fake := krMarket()
	collector := krCollector(t, db, fake)
	fake.broken["20200109"] = true
	if err := collector.CollectKR(t.Context()); err == nil {
		t.Fatal("받지 못한 날이 있으면 오류를 돌려줘야 한다")
	}
	expect(t, db, "SELECT count(*)::text FROM splits WHERE date <= '2020-01-10'", "0")
	expect(t, db, "SELECT count(*)::text FROM market_days WHERE calendar = 'KR' AND state = 'OPEN'", "10")
	fake.broken = nil
	must(t, collector.CollectKR(t.Context()))
	gapped := dump(t, db)

	clean := copyDatabase(t, strings.Replace(db.Config().ConnString(), "/"+db.Config().ConnConfig.Database, "/app", 1))
	must(t, krCollector(t, clean, krMarket()).CollectKR(t.Context()))
	if want := dump(t, clean); withoutRevision(gapped) != withoutRevision(want) {
		t.Errorf("빠진 날을 채운 결과가 다르다\n채움 %s\n처음부터 %s", gapped, want)
	}

	// 열쇠가 거절되면 열쇠가 기록에 남지 않게 알리고 바로 멈춘다.
	fake.rejects = true
	calls := fake.calls.Load()
	collector.Now = func() time.Time { return krNow.AddDate(0, 0, 3) }
	err := collector.CollectKR(t.Context())
	if !errors.Is(err, market.ErrRejected) || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("err = %v", err)
	}
	if fake.calls.Load() != calls+1 {
		t.Errorf("거절된 뒤에도 %d번 불렀다", fake.calls.Load()-calls)
	}
	collector.FSC.BaseURL = "http://127.0.0.1:1"
	if err := collector.CollectKR(t.Context()); err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("연결 오류에 열쇠가 들어 있다: %v", err)
	}
}

func usMarket(until time.Time) *fakeYahoo {
	split := market.Date(2026, 6, 10)
	index, stock := &yahooSeries{}, &yahooSeries{splits: map[time.Time][2]float64{split: {10, 1}}}
	for day := market.Date(2020, 1, 2); !day.After(until); day = day.AddDate(0, 0, 1) {
		if !market.IsWeekday(day) || day.Equal(market.Date(2026, 6, 19)) {
			continue
		}
		price := 1200.0
		if !day.Before(split) {
			price = 121
		}
		index.days, index.closes = append(index.days, day), append(index.closes, 5000)
		stock.days, stock.closes = append(stock.days, day), append(stock.closes, price)
	}
	return &fakeYahoo{series: map[string]*yahooSeries{"^GSPC": index, "^IXIC": index, "NVDA": stock}}
}

func usCollector(t *testing.T, db *pgxpool.Pool, fake *fakeYahoo, now *time.Time) *collect.Collector {
	collector := collect.New(&store.Store{DB: db})
	collector.Now = func() time.Time { return *now }
	collector.YahooInterval = 0
	// 지수는 DB를 만든 때부터 받게 되어 있는데 검사의 시계는 그보다 앞이다.
	_, err := db.Exec(t.Context(), "UPDATE collections SET next_attempt_at = 'epoch'")
	must(t, err)
	collector.Yahoo = &yahoo.Client{BaseURL: serve(t, fake), HTTP: http.DefaultClient, Now: collector.Now}
	return collector
}

func addNVDA(t *testing.T, s *store.Store) int {
	t.Helper()
	list := []market.Instrument{{SeriesKey: "US|NVDA", Kind: market.Stock, Ticker: "NVDA", Name: "NVIDIA Corporation", SourceSymbol: "NVDA", Market: "NASDAQ"}}
	must(t, s.SaveUSInstruments(t.Context(), list, market.Date(2026, 6, 1)))
	found, err := s.ByKeys(t.Context(), []string{"US|NVDA"})
	must(t, err)
	return found[0].ID
}

func testUS(t *testing.T, db *pgxpool.Pool) {
	// 분할 전날 장이 끝난 뒤에 처음 받는다.
	now := time.Date(2026, 6, 9, 20, 0, 0, 0, market.NewYork)
	fake := usMarket(market.Date(2026, 6, 26))
	collector := usCollector(t, db, fake, &now)
	id := addNVDA(t, collector.Store)
	state, created, err := collector.Store.Request(t.Context(), id, now)
	must(t, err)
	if state != "QUEUED" || !created {
		t.Fatalf("state %s created %v", state, created)
	}
	if _, created, err = collector.Store.Request(t.Context(), id, now); err != nil || created {
		t.Fatalf("두 번 부탁해도 한 번만 받아야 한다: %v %v", created, err)
	}
	must(t, collector.CollectUS(t.Context()))
	last := "SELECT concat_ws(' ', date, close, volume) FROM prices WHERE instrument_id = (SELECT id FROM instruments WHERE series_key = 'US|NVDA') ORDER BY date DESC LIMIT 1"
	expect(t, db, last, "2026-06-09 1200 1000")
	expect(t, db, "SELECT min(date)::text FROM raw_prices", "2020-01-02")
	expect(t, db, "SELECT string_agg(state, ' ') FROM collections", "READY READY READY")

	// 지수만 날마다 이어 받는다. 아직 구독이 없는 종목은 부탁받았을 때만 받는다.
	now = time.Date(2026, 6, 22, 20, 0, 0, 0, market.NewYork)
	fake.froms = nil
	must(t, collector.CollectUS(t.Context()))
	if len(fake.froms) != 2 {
		t.Errorf("지수 두 개만 받아야 한다: %v", fake.froms)
	}
	expect(t, db, "SELECT state FROM market_days WHERE calendar = 'US' AND date = '2026-06-19'", "CLOSED")

	// 분할 뒤에 이어 받으면 앞의 가격이 새 기준으로 바뀌고 원본은 그대로다.
	_, err = db.Exec(t.Context(), "UPDATE collections SET state = 'QUEUED', last_full_at = $2 WHERE instrument_id = $1", id, now)
	must(t, err)
	must(t, collector.CollectUS(t.Context()))
	expect(t, db, last, "2026-06-22 121 1000")
	expect(t, db, "SELECT concat_ws(' ', p.close, p.volume, r.close, r.volume) FROM prices p JOIN raw_prices r USING (instrument_id, date) WHERE instrument_id = (SELECT id FROM instruments WHERE series_key = 'US|NVDA') AND date = '2021-03-01'",
		"120 10000 1200 1000")
	expect(t, db, "SELECT concat_ws(' ', date, from_quantity, to_quantity, source, state) FROM splits", "2026-06-10 1 10 YAHOO APPLIED")

	// 5년치를 통째로 다시 받아도 같다.
	before := dump(t, db)
	_, err = db.Exec(t.Context(), "UPDATE collections SET state = 'QUEUED', last_full_at = NULL WHERE instrument_id = $1", id)
	must(t, err)
	must(t, collector.CollectUS(t.Context()))
	if after := dump(t, db); after != before {
		t.Errorf("다시 받은 뒤 결과가 달라졌다\n전 %s\n후 %s", before, after)
	}

	// 공급원이 분할을 거둬들이면 따라간다.
	fake.series["NVDA"].splits = nil
	_, err = db.Exec(t.Context(), "UPDATE collections SET state = 'QUEUED', last_full_at = NULL WHERE instrument_id = $1", id)
	must(t, err)
	must(t, collector.CollectUS(t.Context()))
	expect(t, db, "SELECT state FROM splits", "CANCELLED")
}

// 분할한 날 장중에 받으면 Yahoo의 지난 가격은 이미 분할을 반영했고, 분할 기록은 있기도 없기도 하다.
func testUSSplitDay(t *testing.T, db *pgxpool.Pool) {
	for _, listed := range []bool{true, false} {
		now := time.Date(2026, 6, 10, 11, 0, 0, 0, market.NewYork)
		fake := usMarket(market.Date(2026, 6, 26))
		collector := usCollector(t, db, fake, &now)
		id := addNVDA(t, collector.Store)
		_, err := db.Exec(t.Context(), "DELETE FROM collections WHERE instrument_id = $1", id)
		must(t, err)
		_, err = db.Exec(t.Context(), "DELETE FROM raw_prices WHERE instrument_id = $1", id)
		must(t, err)
		_, err = db.Exec(t.Context(), "DELETE FROM splits WHERE instrument_id = $1", id)
		must(t, err)
		fake.hideSplits = !listed
		must(t, collector.Store.ReceiveSubscription(t.Context(), eventID(), store.Subscription{
			ID: card1, SeriesKey: "US|NVDA", Active: true, Version: int64(eventCount),
		}, now))
		must(t, collector.CollectUS(t.Context()))
		first := "SELECT concat_ws(' ', r.close, r.volume, p.close) FROM raw_prices r JOIN prices p USING (instrument_id, date) WHERE instrument_id = " + fmt.Sprint(id) + " ORDER BY date LIMIT 1"
		if listed {
			expect(t, db, first, "1200 1000 1200")
		}

		now = time.Date(2026, 6, 11, 20, 0, 0, 0, market.NewYork)
		fake.hideSplits = false
		must(t, collector.CollectUS(t.Context()))
		expect(t, db, first, "1200 1000 120")
		expect(t, db, "SELECT count(DISTINCT close)::text FROM raw_prices WHERE date < '2026-06-10' AND instrument_id = "+fmt.Sprint(id), "1")
	}
}

func testUSFailures(t *testing.T, db *pgxpool.Pool) {
	now := time.Date(2026, 6, 9, 20, 0, 0, 0, market.NewYork)
	fake := usMarket(market.Date(2026, 6, 26))
	fake.status = http.StatusTooManyRequests
	collector := usCollector(t, db, fake, &now)
	states := "SELECT string_agg(state || attempts, ' ') FROM collections"
	for _, hours := range []int{1, 6, 24, 168, 168} {
		must(t, collector.CollectUS(t.Context()))
		until, err := collector.Store.BlockedUntil(t.Context(), collect.ProviderYahoo)
		must(t, err)
		if want := now.Add(time.Duration(hours) * time.Hour); !until.Equal(want) {
			t.Errorf("%v까지 쉬어야 하는데 %v", want, until)
		}
		expect(t, db, states, "QUEUED0 QUEUED0") // 막힌 것은 종목의 실패가 아니다
		now = until
	}
	fake.status = 0
	must(t, collector.CollectUS(t.Context()))
	expect(t, db, states, "READY0 READY0")
	expect(t, db, "SELECT count(*)::text FROM provider_blocks", "0")

	// 공급원이 모르는 종목은 바로, 다른 오류는 네 번 만에 실패로 남는다. 다시 부탁하면 다시 받는다.
	id := addNVDA(t, collector.Store)
	series := fake.series["NVDA"]
	delete(fake.series, "NVDA")
	nvda := "SELECT state || attempts FROM collections WHERE instrument_id = (SELECT id FROM instruments WHERE series_key = 'US|NVDA')"
	_, _, err := collector.Store.Request(t.Context(), id, now)
	must(t, err)
	must(t, collector.CollectUS(t.Context()))
	expect(t, db, nvda, "FAILED1")
	fake.series["NVDA"] = series
	fake.status = http.StatusBadGateway
	_, created, err := collector.Store.Request(t.Context(), id, now)
	must(t, err)
	if !created {
		t.Error("실패한 것은 다시 받아야 한다")
	}
	for _, want := range []string{"QUEUED1", "QUEUED2", "QUEUED3", "FAILED4"} {
		must(t, collector.CollectUS(t.Context()))
		expect(t, db, nvda, want)
		now = now.Add(3 * time.Hour)
	}
}

const nasdaqListed = `Symbol|Security Name|Market Category|Test Issue|Financial Status|Round Lot Size|ETF|NextShares
AAPL|Apple Inc. - Common Stock|Q|N|N|40|N|N
AACIU|Armada Acquisition Corp. III - Units|G|N|N|100|N|N
AACIW|Armada Acquisition Corp. III - Warrant|G|N|N|100|N|N
AACPR|Apogee Acquisition Corp - Rights|G|N|N|100|N|N
AAPB|GraniteShares 2x Long AAPL Daily ETF|G|N|N|100|Y|N
BHFAP|Brighthouse Financial, Inc. - Depositary Shares 6.6% Non-Cumulative Preferred Stock, Series A|Q|N|N|100|N|N
ZVZZT|NASDAQ TEST STOCK|G|Y|N|100|N|N
File Creation Time: 1223202618:01|||||||
`

const otherListed = `ACT Symbol|Security Name|Exchange|CQS Symbol|ETF|Round Lot Size|Test Issue|NASDAQ Symbol
BRK.B|Berkshire Hathaway Inc. New Common Stock|N|BRK.B|N|1|N|BRK.B
BAC$L|Bank of America Corporation Non Cumulative Perpetual Conv Pfd Ser L|N|BACpL|N|1|N|BAC-L
ET|Energy Transfer LP Common Units|N|ET|N|100|N|ET
XYZ.U|Xyz Acquisition Corp. Units, each consisting of one share and one-half of one warrant|N|XYZ.U|N|100|N|XYZ=
XYZ.WS|Xyz Acquisition Corp. Warrants|A|XYZ.WS|N|100|N|XYZ+
SPY|State Street SPDR S&P 500 ETF Trust|P|SPY|Y|40|N|SPY
VXX|iPath Series B S&P 500 VIX Short-Term Futures ETN|Z|VXX|Y|100|N|VXX
SH|ProShares Short S&P500|P|SH|Y|100|N|SH
MINT|PIMCO Enhanced Short Maturity Active Exchange-Traded Fund|P|MINT|Y|100|N|MINT
DDS|Dillard's, Inc. Common Stock|F|DDS|N|40|N|DDS
NEWX|New Exchange Corp. Common Stock|?|NEWX|N|100|N|NEWX
File Creation Time: 1223202618:01|||||||
`

func testUSSymbols(t *testing.T, db *pgxpool.Pool) {
	files := map[string]string{"/nasdaqlisted.txt": nasdaqListed, "/otherlisted.txt": otherListed}
	collector := collect.New(&store.Store{DB: db})
	collector.Nasdaq = &nasdaq.Client{HTTP: http.DefaultClient, BaseURL: serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, files[r.URL.Path])
	}))}
	must(t, collector.CollectSymbols(t.Context()))
	list := `SELECT string_agg(concat_ws(' ', ticker, source_symbol, market, kind, CASE WHEN leveraged THEN 'X' END), ', ' ORDER BY ticker COLLATE "C")
		FROM instruments WHERE calendar = 'US' AND kind <> 'INDEX' AND listed`
	want := "AAPB AAPB NASDAQ ETF X, AAPL AAPL NASDAQ STOCK, BAC$L BAC-PL NYSE STOCK, BHFAP BHFAP NASDAQ STOCK, " +
		"BRK.B BRK-B NYSE STOCK, DDS DDS TXSE STOCK, ET ET NYSE STOCK, MINT MINT NYSE_ARCA ETF, NEWX NEWX OTHER STOCK, " +
		"SH SH NYSE_ARCA ETF X, SPY SPY NYSE_ARCA ETF, VXX VXX CBOE ETN"
	expect(t, db, list, want)
	expect(t, db, "SELECT name FROM instruments WHERE ticker = 'AAPL'", "애플")
	// 한글 이름이 있는 종목은 한글과 영문 어느 쪽으로도 맨 앞에 나온다.
	for text, first := range map[string]string{"애플": "AAPL", "apple": "AAPL", "버크셔 해서웨이": "BRK.B", "berkshire": "BRK.B", "dillard": "DDS"} {
		found, err := (&store.Store{DB: db}).Search(t.Context(), text, 10)
		if err != nil || len(found) == 0 || found[0].Ticker != first {
			t.Errorf("%q: %v, %v", text, found, err)
		}
	}

	// 끊긴 파일이나 갑자기 줄어든 목록으로 종목을 지우지 않는다.
	files["/nasdaqlisted.txt"] = nasdaqListed[:300]
	if err := collector.CollectSymbols(t.Context()); err == nil {
		t.Error("끊긴 파일을 받아들였다")
	}
	lines := strings.SplitAfter(nasdaqListed, "\n")
	files["/nasdaqlisted.txt"], files["/otherlisted.txt"] = nasdaqListed, strings.Join(strings.SplitAfter(otherListed, "\n")[8:], "")
	files["/otherlisted.txt"] = otherListed[:strings.Index(otherListed, "\n")+1] + files["/otherlisted.txt"]
	if err := collector.CollectSymbols(t.Context()); !errors.Is(err, store.ErrListShrank) {
		t.Errorf("err = %v", err)
	}
	expect(t, db, list, want)

	files["/nasdaqlisted.txt"], files["/otherlisted.txt"] = strings.Replace(nasdaqListed, lines[5], "", 1), otherListed
	must(t, collector.CollectSymbols(t.Context()))
	expect(t, db, "SELECT string_agg(ticker, ' ') FROM instruments WHERE NOT listed", "AAPB")
}

func prices(key string) string {
	return `SELECT string_agg(concat_ws(' ', to_char(p.date, 'DD'), p.close, p.volume), ', ' ORDER BY p.date)
		FROM prices p JOIN instruments i ON i.id = p.instrument_id
		WHERE i.series_key = '` + key + `' AND p.date BETWEEN '2020-01-10' AND '2020-01-14'`
}

// dump는 가격, 분할, 달력, 판을 한 줄로 모은다. 물어본 시각은 뺀다.
func dump(t *testing.T, db *pgxpool.Pool) string {
	t.Helper()
	return query(t, db, `SELECT concat_ws(' ',
		(SELECT concat(count(*), ':', md5(string_agg(concat_ws(',', series_key, r.date, r.open, r.close, r.volume, r.change, r.listed_shares), ';' ORDER BY series_key, r.date))) FROM raw_prices r JOIN instruments i ON i.id = instrument_id),
		(SELECT concat(count(*), ':', md5(string_agg(concat_ws(',', series_key, p.date, p.open, p.high, p.low, p.close, p.volume), ';' ORDER BY series_key, p.date))) FROM prices p JOIN instruments i ON i.id = instrument_id),
		(SELECT string_agg(concat_ws(',', series_key, s.date, s.kind, s.from_quantity, s.to_quantity, s.state), ';' ORDER BY series_key, s.date) FROM splits s JOIN instruments i ON i.id = instrument_id),
		(SELECT md5(string_agg(concat_ws(',', calendar, date, state), ';' ORDER BY calendar, date)) FROM market_days),
		'revision', (SELECT string_agg(market || revision, ',' ORDER BY market) FROM market_revisions))`)
}

func withoutRevision(dump string) string {
	before, _, _ := strings.Cut(dump, " revision ")
	return before
}

func query(t *testing.T, db *pgxpool.Pool, sql string) string {
	t.Helper()
	var got *string
	if err := db.QueryRow(t.Context(), sql).Scan(&got); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("%v\n%s", err, sql)
	}
	if got == nil {
		return ""
	}
	return *got
}

func expect(t *testing.T, db *pgxpool.Pool, sql, want string) {
	t.Helper()
	if got := query(t, db, sql); got != want {
		t.Errorf("%s\n결과 %s\n기대 %s", sql, got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func cancelSplit(t *testing.T, s *store.Store, key string, date time.Time) {
	t.Helper()
	var id string
	must(t, s.DB.QueryRow(t.Context(), `
		SELECT s.id FROM splits s JOIN instruments i ON i.id = s.instrument_id
		WHERE i.series_key = $1 AND s.date = $2`, key, date).Scan(&id))
	_, err := s.DecideSplit(t.Context(), id, false)
	must(t, err)
}
