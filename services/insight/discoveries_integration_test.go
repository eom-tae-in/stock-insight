//go:build integration

package main

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/insight/internal/discover"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/llm"
	"github.com/eom-tae-in/stock-insight/services/insight/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

func naver(keyword string) string { return "naver|" + keyword + "|device=all|gender=all|age=all" }

// start는 analysis처럼 찾기를 시작한다.
func (c *client) start(base, target string, wantCreated bool) (id string) {
	c.t.Helper()
	body := compact(c.t, map[string]string{"base_series_key": base, "target": target})
	started := c.call(c.valid("internal"), "POST", "/api/v1/internal/discoveries", body, 202)
	if started["created"] != wantCreated {
		c.t.Errorf("created = %v, want %v", started["created"], wantCreated)
	}
	return started["discovery_id"].(string)
}

// step은 찾기를 한 단계 나아가게 하고 진행 상황을 준다. 할 일이 없었으면 앞에 "쉼"이 붙는다.
func (c *client) step(id string) string {
	c.t.Helper()
	worked, err := c.discoveries.Step(c.t.Context())
	must(c.t, err)
	if !worked {
		return "쉼 " + c.progress(id)
	}
	return c.progress(id)
}

func (c *client) progress(id string) string {
	c.t.Helper()
	d := c.call(c.valid("openid"), "GET", "/api/v1/discoveries/"+id, "", 200)
	progress := d["progress"].(map[string]any)
	return fmt.Sprint(d["state"], " ", d["stage"], " ", progress["done"], "/", progress["total"], " 통과 ", d["passed_count"])
}

// results는 "순위 이름 판정 시차" 줄이다.
func (c *client) results(id, query string) string {
	c.t.Helper()
	body := c.call(c.valid("openid"), "GET", "/api/v1/discoveries/"+id+"/results?"+query, "", 200)
	lines := []string{fmt.Sprint("모두 ", body["total"], " 다음 ", body["next_cursor"])}
	for _, item := range body["items"].([]any) {
		item := item.(map[string]any)
		relation := item["relation"].(map[string]any)
		line := fmt.Sprint(item["rank"], " ", item["name"], " ", relation["verdict"], " ", relation["lag_weeks"])
		if stock, ok := item["stock"].(map[string]any); ok {
			line += fmt.Sprint(" ", stock["ticker"], " ", stock["market"])
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func testKeywordDiscovery(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	// 반도체를 따라 움직인 삼성전자에서 찾는다. HBM은 수집한 적이 없고 관계도 없다.
	hidden := c.world.search(5)
	c.world.set(func() { c.world.series[naver("hbm")], c.world.states[naver("hbm")] = hidden, "NOT_COLLECTED" })
	c.world.arriving = []string{"QUEUED"}
	c.selector.names = []string{"반도체", "HBM", "hbm", "a|b", "없는 말"}

	find := "/api/v1/discoveries?" + url.Values{"base_series_key": {samsung}, "target": {"KEYWORD"}}.Encode()
	if items := c.call(c.valid("openid"), "GET", find, "", 200)["items"].([]any); len(items) != 0 {
		t.Errorf("아직 없어야 한다: %v", items)
	}
	id := c.start(samsung, "KEYWORD", true)
	same(t, c.start(samsung, "KEYWORD", false), id)
	same(t, c.progress(id), "RUNNING SELECTING 0/0 통과 <nil>")
	c.call(c.valid("openid"), "GET", "/api/v1/discoveries/"+id+"/results", "", 409)

	same(t, c.step(id), "RUNNING COLLECTING 0/3 통과 <nil>")
	same(t, strings.Join(c.selector.asked, ","), "검색어 삼성전자") // 종목명만 보낸다
	same(t, c.step(id), "RUNNING COLLECTING 1/3 통과 <nil>")
	same(t, strings.Join(c.world.collected, ","), naver("hbm")+","+naver("없는 말"))
	same(t, c.step(id), "쉼 RUNNING COLLECTING 1/3 통과 <nil>") // 2초 뒤에 다시 본다

	// 다시 켜져도 하던 곳에서 이어서 하고, 이미 부탁한 것은 또 부탁하지 않는다.
	c.discoveries = discover.NewWorker(c.store, c.world.client(), c.selector, 0, func() time.Time { return c.now })
	c.world.set(func() { c.world.states[naver("hbm")], c.world.states[naver("없는 말")] = "READY", "FAILED" })
	c.now = c.now.Add(3 * time.Second)
	same(t, c.step(id), "RUNNING CALCULATING 0/3 통과 <nil>")
	same(t, c.step(id), "SUCCEEDED DONE 3/3 통과 1")
	same(t, c.results(id, ""), "모두 1 다음 <nil>\n1 반도체 CLEAR 2")
	// 키워드를 찾은 결과에는 종목의 필터를 쓰지 않는다.
	same(t, c.results(id, "markets=NASDAQ&min_market_cap=1"), "모두 1 다음 <nil>\n1 반도체 CLEAR 2")
	if items := c.call(c.valid("internal"), "GET", find, "", 200)["items"].([]any); len(items) != 1 {
		t.Errorf("끝난 찾기 = %v", items)
	}
	same(t, c.start(samsung, "KEYWORD", false), id)
	same(t, c.step(id), "쉼 SUCCEEDED DONE 3/3 통과 1")

	// 후보의 관심도가 갱신되면 다시 계산한다. 가격 이벤트와 관계없는 키워드로는 하지 않는다.
	receive := func(change store.Change) {
		t.Helper()
		must(t, c.store.ReceiveChange(t.Context(), eventID(), change, c.now))
		c.now = c.now.Add(time.Minute)
	}
	receive(store.Change{Keys: []string{naver("다른 말")}, Interest: true})
	receive(store.Change{All: "KR"})
	same(t, c.step(id), "쉼 SUCCEEDED DONE 3/3 통과 1")
	moved := c.world.series[chip]
	c.world.set(func() { c.world.series[naver("hbm")], c.world.series[chip] = moved, hidden })
	receive(store.Change{Keys: []string{naver("hbm")}, Interest: true})
	same(t, c.step(id), "SUCCEEDED DONE 3/3 통과 1")
	same(t, c.results(id, ""), "모두 1 다음 <nil>\n1 HBM CLEAR 2")

	// 다시 계산하지 못하면 전의 결과를 그대로 준다.
	c.world.set(func() { c.world.broken = true })
	receive(store.Change{Keys: []string{chip}, Interest: true})
	same(t, c.step(id), "SUCCEEDED DONE 3/3 통과 1")
	c.world.set(func() { c.world.broken = false })

	// 끝나고 30일이 지나면 없는 찾기다. 다시 시작하면 후보부터 새로 고른다.
	c.now = c.now.AddDate(0, 0, 31)
	if items := c.call(c.valid("openid"), "GET", find, "", 200)["items"].([]any); len(items) != 0 {
		t.Errorf("30일이 지났다: %v", items)
	}
	if again := c.start(samsung, "KEYWORD", true); again == id {
		t.Error("새 찾기여야 한다")
	}
	c.call(c.valid("openid"), "GET", "/api/v1/discoveries/"+id, "", 404)
}

func testKoreanDiscovery(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	// 삼성전자를 닮은 종목 셋과 관계없는 종목 20개
	add := func(key, name, market, product string, value float64, leveraged bool, days []day) {
		one := stock(key, name, market, product, 1e11, value)
		one.Leveraged = leveraged
		c.world.stocks[key], c.world.series[key] = one, days
	}
	interest := c.world.series[chip]
	add("KR|1", "작은 회사", "KOSDAQ", "STOCK", 5e8, false, c.world.walk(31, 0.005, interest, 1))
	add("KR|2", "반도체 레버리지", "KOSPI", "ETF", 5e9, true, c.world.walk(32, 0.003, interest, 0))
	add("KR|3", "반도체 ETF", "KOSPI", "ETF", 5e9, false, c.world.walk(33, 0.006, interest, 0))
	add("KR|4", "새로 상장", "KOSPI", "STOCK", 5e9, false, c.world.walk(34, 0.003, interest, 0)[1200:])
	for i := range 20 {
		add(fmt.Sprint("KR|9", i), fmt.Sprint("무관 ", i), "KOSPI", "STOCK", 5e9, false, c.world.walk(uint64(200+i), 0.02, nil, 0))
	}

	id := c.start(chip, "KR_STOCK", true)
	same(t, c.progress(id), "RUNNING CALCULATING 0/0 통과 <nil>")
	same(t, c.step(id), "SUCCEEDED DONE 25/25 통과 4")
	if len(c.selector.asked) != 0 {
		t.Errorf("국내 종목은 Claude에 묻지 않는다: %v", c.selector.asked)
	}
	for query, want := range map[string]string{
		// 기본은 거래대금 10억 원 이상이고 레버리지를 뺀다.
		"": "모두 2 다음 <nil>\n1 삼성전자 CLEAR 2 005930 KOSPI\n2 반도체 ETF CLEAR 0 3 KOSPI",
		"include_leveraged=true&product_types=ETF":                     "모두 2 다음 <nil>\n1 반도체 레버리지 CLEAR 0 2 KOSPI\n2 반도체 ETF CLEAR 0 3 KOSPI",
		"min_average_trading_value=0&markets=KOSDAQ&markets=NYSE_ARCA": "모두 1 다음 <nil>\n1 작은 회사 CLEAR 1 1 KOSDAQ",
		"min_market_cap=1000000000000":                                 "모두 1 다음 <nil>\n1 삼성전자 CLEAR 2 005930 KOSPI",
		"limit=1":                                                      "모두 2 다음 1\n1 삼성전자 CLEAR 2 005930 KOSPI",
		"limit=1&cursor=1":                                             "모두 2 다음 <nil>\n2 반도체 ETF CLEAR 0 3 KOSPI",
		"cursor=9":                                                     "모두 2 다음 <nil>",
	} {
		t.Run(query, func(t *testing.T) { same(t, c.results(id, query), want) })
	}
	for _, query := range []string{
		"limit=0", "limit=101", "cursor=x", "markets=SEOUL", "product_types=ELW", "min_market_cap=-1", "min_market_cap=NaN",
		"include_leveraged=yes",
	} {
		c.call(c.valid("openid"), "GET", "/api/v1/discoveries/"+id+"/results?"+query, "", 400)
	}

	// 같은 판이면 종가를 다시 받지 않고, 새 판이 나오면 모두 다시 받는다.
	const closings = "/api/v1/internal/closing-prices"
	again := func() int {
		t.Helper()
		before := c.world.count(closings)
		must(t, c.store.ReceiveChange(t.Context(), eventID(), store.Change{Keys: []string{chip}, Interest: true}, c.now))
		c.now = c.now.Add(time.Minute)
		c.step(id)
		return c.world.count(closings) - before
	}
	if got := again(); got != 1 {
		t.Errorf("같은 판인데 %d번 불렀다", got)
	}
	c.world.set(func() {
		c.world.revision++
		c.world.series[samsung] = c.world.walk(40, 0.02, nil, 0)
	})
	if got := again(); got != 1+13 {
		t.Errorf("새 판을 %d번에 받았다", got)
	}
	same(t, c.results(id, ""), "모두 1 다음 <nil>\n1 반도체 ETF CLEAR 0 3 KOSPI")

	// Google 키워드는 끝난 주의 값으로 비교한다.
	weekly := c.world.search(2)
	c.world.set(func() {
		c.world.revision++
		c.world.series[samsung] = c.world.walk(41, 0.002, weekly, 1)
	})
	id = c.start(google, "KR_STOCK", true)
	c.step(id)
	if got := c.results(id, "limit=1"); !strings.Contains(got, "1 삼성전자 CLEAR 1 ") {
		t.Errorf("Google로 찾은 결과\n%s", got)
	}
}

func testAmericanDiscovery(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	c.world.set(func() {
		for key, name := range map[string]string{"US|BRK.B": "버크셔 해서웨이", "US|BRK$B": "다른 우선주", "US|SMH": "반도체 ETF"} {
			one := stock(key, name, "NYSE_ARCA", "ETF", 1e9, 0)
			one.MarketCap, one.AverageTradingValue = nil, nil
			c.world.stocks[key] = one
		}
		c.world.series["US|SMH"] = c.world.walk(50, 0.003, c.world.series[chip], 0)
		c.world.series["US|BRK.B"] = c.world.walk(51, 0.02, nil, 0)
		c.world.states["US|SMH"] = "NOT_COLLECTED"
	})
	c.selector.names = []string{"smh", "BRK-B", "NVDA", "NVDA.", "ZZZZ"}
	id := c.start(chip, "US_STOCK", true)
	same(t, c.step(id), "RUNNING COLLECTING 0/3 통과 <nil>")
	same(t, strings.Join(c.selector.asked, ","), "종목 반도체")
	value := 7e7
	c.world.set(func() { // 거래대금은 가격을 받은 뒤에 생긴다
		one := c.world.stocks["US|SMH"]
		one.AverageTradingValue = &value
		c.world.stocks["US|SMH"] = one
	})
	same(t, c.step(id), "RUNNING CALCULATING 0/3 통과 <nil>")
	same(t, strings.Join(c.world.collected, ","), "US|SMH")
	same(t, c.step(id), "SUCCEEDED DONE 3/3 통과 1")
	same(t, c.results(id, ""), "모두 1 다음 <nil>\n1 반도체 ETF CLEAR 0 SMH NYSE_ARCA")
	same(t, c.results(id, "min_average_trading_value=60000000"), "모두 1 다음 <nil>\n1 반도체 ETF CLEAR 0 SMH NYSE_ARCA")
	same(t, c.results(id, "min_market_cap=1"), "모두 0 다음 <nil>")

	// 고른 것이 하나도 없으면 못 찾은 것으로 끝난다.
	c.selector.names = []string{"ZZZZ"}
	id = c.start(google, "US_STOCK", true)
	same(t, c.step(id), "SUCCEEDED DONE 0/0 통과 0")
	same(t, c.results(id, ""), "모두 0 다음 <nil>")
}

func testDiscoveryQuota(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	spent := func() (sum int64) {
		t.Helper()
		must(t, db.QueryRow(t.Context(), "SELECT coalesce(sum(nano_dollars), 0)::bigint FROM llm_spending").Scan(&sum))
		return sum
	}
	c.discoveries = discover.NewWorker(c.store, c.world.client(), c.selector, llm.MaxCost+100_000, func() time.Time { return c.now })
	c.selector.names = []string{"반도체", "HBM"}
	c.world.series[naver("hbm")], c.world.states[naver("hbm")] = c.world.search(5), "NOT_COLLECTED"
	c.world.arriving = []string{"WAITING_QUOTA"}

	// 실제로 든 만큼만 남긴다.
	id := c.start(samsung, "KEYWORD", true)
	same(t, c.step(id), "RUNNING COLLECTING 0/2 통과 <nil>")
	if got := spent(); got != 200_000 {
		t.Errorf("쓴 돈 = %d", got)
	}

	// 네이버의 몫이 없으면 기다리고, 오래 걸려도 실패로 끝내지 않는다.
	same(t, c.step(id), "WAITING_QUOTA COLLECTING 1/2 통과 <nil>")
	c.now = c.now.AddDate(0, 0, 9)
	same(t, c.step(id), "WAITING_QUOTA COLLECTING 1/2 통과 <nil>")

	// 이번 달 Claude 예산이 모자라면 부르지 않는다. 같은 종목명은 고른 것을 다시 쓴다.
	other := c.start(nvidia, "KEYWORD", true)
	same(t, c.step(other), "WAITING_QUOTA SELECTING 0/0 통과 <nil>")
	if len(c.selector.asked) != 1 {
		t.Errorf("예산을 넘겨 불렀다: %v", c.selector.asked)
	}
	_, err := db.Exec(t.Context(), "UPDATE discoveries SET state = 'FAILED', finished_at = now() WHERE id = $1", id)
	must(t, err)
	id = c.start(samsung, "KEYWORD", true)
	same(t, c.step(id), "RUNNING COLLECTING 0/2 통과 <nil>")
	if len(c.selector.asked) != 1 {
		t.Errorf("30일 안에 다시 물었다: %v", c.selector.asked)
	}

	// 달이 바뀌고 몫이 생기면 스스로 이어진다.
	c.world.set(func() { c.world.states[naver("hbm")] = "READY" })
	c.now = time.Date(2027, 1, 1, 0, 0, 1, 0, time.UTC)
	for range 6 {
		_, err := c.discoveries.Step(t.Context())
		must(t, err)
	}
	same(t, c.progress(id), "SUCCEEDED DONE 2/2 통과 1")
	same(t, c.progress(other), "SUCCEEDED DONE 2/2 통과 0")
}

func testDiscoveryFailure(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	request := func(base, target string) string {
		return compact(t, map[string]string{"base_series_key": base, "target": target})
	}
	begin := func(body, scope string, status int, code string) {
		t.Helper()
		got := c.call(c.valid(scope), "POST", "/api/v1/internal/discoveries", body, status)
		if got["code"] != code {
			t.Errorf("%s = %v, want %s", body, got["code"], code)
		}
	}
	begin(request(samsung, "KEYWORD"), "openid", 403, "FORBIDDEN")
	begin(request(samsung, "KR_STOCK"), "internal", 400, "INVALID_REQUEST")
	begin(request(chip, "KEYWORD"), "internal", 400, "INVALID_REQUEST")
	begin(request(chip, "ELW"), "internal", 400, "INVALID_REQUEST")
	begin(`[`, "internal", 400, "INVALID_REQUEST")
	begin(request("KR|없음", "KEYWORD"), "internal", 404, "SERIES_NOT_FOUND")
	begin(request("naver|x", "KR_STOCK"), "internal", 404, "SERIES_NOT_FOUND")
	c.call(c.valid("openid"), "GET", "/api/v1/discoveries?target=KEYWORD&base_series_key=INDEX%7CKOSPI", "", 400)
	c.call(c.valid("openid"), "GET", "/api/v1/discoveries/0193f0d0-0000-7000-8000-000000000001", "", 404)
	c.call(c.valid("openid"), "GET", "/api/v1/discoveries/0193f0d0-0000-7000-8000-000000000001/results", "", 404)
	c.world.set(func() { c.world.broken = true })
	begin(request(samsung, "KEYWORD"), "internal", 503, "UPSTREAM_UNAVAILABLE")
	c.world.set(func() { c.world.broken = false })

	// 다시 해도 같은 실패는 바로 끝내고, 다시 시작하면 새 찾기다.
	c.selector.err = llm.ErrRefused
	id := c.start(samsung, "KEYWORD", true)
	same(t, c.step(id), "FAILED SELECTING 0/0 통과 <nil>")
	c.call(c.valid("openid"), "GET", "/api/v1/discoveries/"+id+"/results", "", 409)

	// 잠깐의 실패는 다시 하고, 한 시간 안에 되면 이어진다.
	c.selector.err = fmt.Errorf("바쁘다")
	second := c.start(samsung, "KEYWORD", true)
	if second == id {
		t.Error("실패한 찾기를 다시 줬다")
	}
	for range 5 {
		same(t, c.step(second), "RUNNING SELECTING 0/0 통과 <nil>")
		c.now = c.now.Add(3 * time.Minute)
	}
	c.selector.err, c.selector.names = nil, []string{"반도체", "HBM"}
	c.world.arriving = []string{"COLLECTING"}
	same(t, c.step(second), "RUNNING COLLECTING 0/2 통과 <nil>")

	// 한 시간이 지나도 오지 않는 후보는 빼고 계산한다.
	same(t, c.step(second), "RUNNING COLLECTING 1/2 통과 <nil>")
	c.now = c.now.Add(61 * time.Minute)
	same(t, c.step(second), "RUNNING CALCULATING 0/2 통과 <nil>")
	same(t, c.step(second), "SUCCEEDED DONE 2/2 통과 1")

	// 기준 시계열을 수집하지 못하면 실패다.
	c.world.arriving = []string{"FAILED"}
	third := c.start(naver("처음 보는 말"), "KR_STOCK", true)
	same(t, c.step(third), "FAILED CALCULATING 0/0 통과 <nil>")

	// 지수가 없으면 "관계 없음"으로 끝내지 않고 기다리다 실패한다.
	c.world.set(func() { c.world.series["INDEX|KOSPI"] = []day{} })
	fourth := c.start(chip, "KR_STOCK", true)
	same(t, c.step(fourth), "RUNNING CALCULATING 0/0 통과 <nil>")
	c.now = c.now.Add(61 * time.Minute)
	same(t, c.step(fourth), "FAILED CALCULATING 0/0 통과 <nil>")

	// Claude의 열쇠가 없으면 시작하지 않는다. 국내 종목은 찾을 수 있다.
	keyless := discover.NewWorker(c.store, c.world.client(), nil, 0, func() time.Time { return c.now })
	if _, _, err := keyless.Start(t.Context(), nvidia, "KEYWORD"); err == nil {
		t.Error("열쇠 없이 시작했다")
	}
	_, created, err := keyless.Start(t.Context(), google, "KR_STOCK")
	if must(t, err); !created {
		t.Error("국내 종목 찾기를 시작하지 못했다")
	}
	c.world.set(func() { delete(c.world.stocks, samsung) })
	if _, _, err := keyless.Start(t.Context(), naver("또 다른 말"), "KR_STOCK"); err == nil {
		t.Error("가격이 하나도 없는데 시작했다")
	}
}

func testDiscoveryRace(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	var group sync.WaitGroup
	var mu sync.Mutex
	ids, count := map[string]bool{}, 0
	for range 20 {
		group.Go(func() {
			id, created, err := c.store.StartDiscovery(t.Context(), samsung, "KEYWORD", c.now)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Error(err)
			}
			ids[id] = true
			if created {
				count++
			}
		})
	}
	group.Wait()
	if len(ids) != 1 || count != 1 {
		t.Errorf("찾기 %d개, 새로 시작 %d번", len(ids), count)
	}

	// 집은 뒤 5분이 지나 다른 일꾼이 가져가면 늦게 끝난 쪽은 적지 못한다.
	slow, err := c.store.NextDiscovery(t.Context(), c.now)
	must(t, err)
	if again, err := c.store.NextDiscovery(t.Context(), c.now); err != nil || again != nil {
		t.Errorf("같은 찾기를 둘이 집었다: %v", err)
	}
	c.now = c.now.Add(6 * time.Minute)
	fast, err := c.store.NextDiscovery(t.Context(), c.now)
	must(t, err)
	fast.Stage, fast.Total = "COLLECTING", 7
	must(t, c.store.SaveDiscovery(t.Context(), fast, c.now, nil))
	must(t, c.store.SaveDiscovery(t.Context(), slow, c.now, nil))
	same(t, c.progress(slow.ID), "RUNNING COLLECTING 0/7 통과 <nil>")
}

func testAdminBudget(t *testing.T, db *pgxpool.Pool) {
	c := newClient(t, db)
	const path = "/api/v1/admin/discoveries/budget"
	_, err := c.store.Spend(t.Context(), c.now.AddDate(0, 0, 1-c.now.Day()), 250_000_000, 1_000_000_000)
	must(t, err)
	budget := c.call(c.admin(), "GET", path, "", 200)
	if budget["used_usd"] != 0.25 || budget["limit_usd"] != 10*float64(llm.MaxCost)/1e9 {
		t.Errorf("budget = %v", budget)
	}
	c.call(c.valid("openid"), "GET", path, "", 403)
	c.call(c.valid("internal"), "GET", path, "", 403)
	c.call("", "GET", path, "", 401)
}
