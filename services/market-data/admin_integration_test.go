//go:build integration

package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/fsc"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
	"github.com/jackc/pgx/v5/pgxpool"
)

const adminPrices = "/api/v1/admin/prices"

func testAdmin(t *testing.T, db *pgxpool.Pool) {
	kr := krMarket()
	must(t, krCollector(t, db, kr).CollectKR(t.Context()))
	c := newClient(t, db, krNow)
	state := func() string {
		parts := []string{}
		for _, item := range c.call(c.admin(), "GET", adminPrices+"/status", "", 200)["items"].([]any) {
			item := item.(map[string]any)
			parts = append(parts, item["source"].(string)+" "+item["state"].(string)+" "+compact(t, item["data_through"])+" "+compact(t, item["failed_count"]))
		}
		return strings.Join(parts, ", ")
	}
	expected := func(want string) {
		t.Helper()
		if got := state(); got != want {
			t.Errorf("상태 %s\n기대 %s", got, want)
		}
	}

	// 설정하지 않은 공급원은 꺼짐이다. 국내는 다음 영업일 13시에서 하루가 더 지나면 늦은 것이다.
	last := query(t, db, "SELECT to_char(max(date), 'YYYY-MM-DD') FROM market_days WHERE state = 'OPEN'")
	expected(`KR OFF "` + last + `" 0, US OFF null 0, INDEX OFF null 0`)
	c.collector.FSC = &fsc.Client{}
	expected(`KR OK "` + last + `" 0, US OFF null 0, INDEX OK null 0`)
	c.now = krNow.AddDate(0, 0, 7)
	expected(`KR LATE "` + last + `" 0, US OFF null 0, INDEX LATE null 0`)

	// 미국은 막힘, 늦음, 실패를 보여 주고 다시 받게 한다.
	c.now = time.Date(2026, 6, 9, 20, 0, 0, 0, market.NewYork)
	yahoo := usMarket(market.Date(2026, 6, 9))
	c.collector.Yahoo = usCollector(t, db, yahoo, &c.now).Yahoo
	c.collector.FSC, c.collector.YahooInterval = nil, 0
	id := addNVDA(t, c.collector.Store)
	_, _, err := c.collector.Store.Request(t.Context(), id, c.now)
	must(t, err)
	yahoo.status = http.StatusTooManyRequests
	must(t, c.collector.CollectUS(t.Context()))
	expected(`KR OFF "` + last + `" 0, US BLOCKED null 0, INDEX BLOCKED null 0`)

	recollect := func(body string, want int) string {
		return compact(t, c.call(c.admin(), "POST", adminPrices+"/recollections", body, want)["requeued"])
	}
	yahoo.status = 0
	stock := yahoo.series["NVDA"]
	delete(yahoo.series, "NVDA")
	recollect(`{"source":"US"}`, 202) // 막힘을 푼다
	must(t, c.collector.CollectUS(t.Context()))
	expected(`KR OFF "` + last + `" 0, US OK "2026-06-09" 1, INDEX OK "` + last + `" 0`)
	failures := c.call(c.admin(), "GET", adminPrices+"/failures", "", 200)["items"].([]any)
	failure := failures[0].(map[string]any)
	if len(failures) != 1 || failure["name"] != "NVIDIA Corporation" || failure["next_attempt_at"] != nil || failure["last_failed_at"] == nil {
		t.Errorf("실패 목록 %v", failures)
	}
	yahoo.series["NVDA"] = stock
	if got := recollect(`{"source":"INDEX"}`, 202) + recollect(`{"source":"US","series_keys":["US|NONE"]}`, 202); got != "00" {
		t.Errorf("상관없는 것까지 다시 넣었다: %s", got)
	}
	if got := recollect(`{"source":"US","series_keys":["US|NVDA"]}`, 202); got != "1" {
		t.Errorf("다시 넣은 것 %s", got)
	}
	must(t, c.collector.CollectUS(t.Context()))
	expected(`KR OFF "` + last + `" 0, US OK "2026-06-09" 0, INDEX OK "` + last + `" 0`)
	c.now = c.now.AddDate(0, 0, 2)
	expected(`KR OFF "` + last + `" 0, US LATE "2026-06-09" 0, INDEX LATE "` + last + `" 0`)
	for _, body := range []string{`{`, `{}`, `{"source":"JP"}`, `{"source":"US","series_keys":[]}`} {
		c.call(c.admin(), "POST", adminPrices+"/recollections", body, 400)
	}

	testAdminSplits(t, c, db)

	for _, token := range []string{c.valid("openid"), c.valid("internal")} {
		for _, path := range []string{"/status", "/failures", "/splits"} {
			c.call(token, "GET", adminPrices+path, "", 403)
		}
		c.call(token, "POST", adminPrices+"/recollections", `{"source":"US"}`, 403)
		c.call(token, "PUT", adminPrices+"/splits", `{}`, 403)
		c.call(token, "PATCH", adminPrices+"/splits/"+eventID(), `{"state":"APPLIED"}`, 403)
	}
	c.call("", "GET", adminPrices+"/status", "", 401)
}

func testAdminSplits(t *testing.T, c *client, db *pgxpool.Pool) {
	splits := func(q string) []any {
		return c.call(c.admin(), "GET", adminPrices+"/splits?q="+q, "", 200)["items"].([]any)
	}
	first := splits("")[0].(map[string]any)
	if first["state"] != "REVIEW" || first["series_key"] != "KR|000002" {
		t.Fatalf("확인할 것이 먼저다: %v", first)
	}
	if found := splits("035720"); len(found) != 1 {
		t.Errorf("찾은 기록 %v", found)
	}
	sendAll(t, c.collector.Store)

	// 맞다고 하면 가격에 반영하고, 취소하면 되돌린다. 바뀔 때마다 분할과 가격을 바로 알린다.
	const all = `SELECT string_agg(concat_ws(' ', p.date, p.close), ', ' ORDER BY p.date)
		FROM prices p JOIN instruments i ON i.id = p.instrument_id WHERE i.series_key = 'KR|000002'`
	before := query(t, db, all)
	path := adminPrices + "/splits/" + first["split_id"].(string)
	same(t, c.call(c.admin(), "PATCH", path, `{"state":"APPLIED"}`, 200)["decided_by_admin"], "true")
	if query(t, db, all) == before {
		t.Error("가격이 그대로다")
	}
	expect(t, db, "SELECT string_agg(type, ' ' ORDER BY seq) FROM outbox WHERE published_at IS NULL", "split.detected prices.updated")
	c.call(c.admin(), "PATCH", path, `{"state":"CANCELLED"}`, 200)
	expect(t, db, all, before)
	c.call(c.admin(), "PATCH", path, `{"state":"REVIEW"}`, 400)
	c.call(c.admin(), "PATCH", adminPrices+"/splits/x", `{"state":"APPLIED"}`, 400)
	c.call(c.admin(), "PATCH", adminPrices+"/splits/"+eventID(), `{"state":"APPLIED"}`, 404)

	// 공급원에 없는 분할을 직접 적는다. 다시 적으면 고친다.
	put := func(want int, key, date, from, to string) map[string]any {
		return c.call(c.admin(), "PUT", adminPrices+"/splits",
			`{"series_key":"`+key+`","date":"`+date+`","from":`+from+`,"to":`+to+`}`, want)
	}
	put(200, "KR|000002", "2020-01-14", "1", "3")
	record := put(200, "KR|000002", "2020-01-14", "1", "2")
	same(t, []any{record["source"], record["state"], record["to"]}, `["ADMIN","APPLIED",2]`)
	expect(t, db, "SELECT count(*)::text FROM splits s JOIN instruments i ON i.id = s.instrument_id WHERE i.ticker = '000002' AND s.date = '2020-01-14'", "1")
	put(404, "KR|999999", "2020-01-14", "1", "2")
	put(404, "INDEX|KOSPI", "2020-01-14", "1", "2")
	for _, wrong := range [][3]string{
		{"2020-13-01", "1", "2"}, {"2100-01-01", "1", "2"}, {"2020-01-14", "0", "2"}, {"2020-01-14", "1", "-1"}, {"2020-01-14", "2", "2"},
	} {
		put(400, "KR|000002", wrong[0], wrong[1], wrong[2])
	}
}
