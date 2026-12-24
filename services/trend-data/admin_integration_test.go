//go:build integration

package main

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/quota"
	"github.com/jackc/pgx/v5/pgxpool"
)

const adminInterest = "/api/v1/admin/interest"

func testAdmin(t *testing.T, db *pgxpool.Pool) {
	w := newWorld(t, db)
	c := newClient(t, db, w.now)
	status := func(source int) string {
		t.Helper()
		c.now = w.now
		item := c.call(c.admin(), "GET", adminInterest+"/status", "", 200)["items"].([]any)[source].(map[string]any)
		budget := item["budget"].(map[string]any)
		return fmt.Sprint(item["source"], " ", item["state"], " ", item["data_through"], " ", item["series_count"], " ", item["failed_count"],
			" ", budget["used"], "/", budget["limit"], " ", budget["ends_on"])
	}

	// 설정하지 않은 공급원은 꺼짐이다. SerpApi는 물어보기 전에는 기간을 모른다.
	sameText(t, status(0), "NAVER OFF <nil> 0 0 0/50000 2027-01-01")
	sameText(t, status(1), "GOOGLE OFF <nil> 0 0 0/250 <nil>")
	c.collector.Naver, c.collector.Google = w.collector.Naver, w.collector.Google
	w.subscribe(card1, chip, true)
	w.subscribe(card1, googleKey("nvidia"), true)
	w.collect()
	sameText(t, status(0), "NAVER OK 2026-12-09 1 0 2/50000 2027-01-01")
	sameText(t, status(1), "GOOGLE OK 2026-12-05 1 0 1/250 2027-01-05")

	// 하루는 기다리고, 그보다 늦으면 알린다.
	w.now = w.now.AddDate(0, 0, 1)
	sameText(t, status(0)[:8], "NAVER OK")
	w.now = w.now.AddDate(0, 0, 1)
	sameText(t, status(0)[:10], "NAVER LATE")

	// 멈춘 검색어를 보고 다시 받는다.
	w.naver.published = w.naver.published.AddDate(0, 0, 2)
	w.naver.failing["거절"] = http.StatusBadRequest
	w.request(naverKey("거절"), quota.User)
	w.collect()
	failure := c.call(c.admin(), "GET", adminInterest+"/failures", "", 200)["items"].([]any)[0].(map[string]any)
	if failure["name"] != "거절" || failure["next_attempt_at"] != nil || failure["last_failed_at"] == nil || failure["reason"] == "" {
		t.Errorf("실패 %v", failure)
	}
	recollect := func(body string, want int) any {
		return c.call(c.admin(), "POST", adminInterest+"/recollections", body, want)["requeued"]
	}
	delete(w.naver.failing, "거절")
	if count := recollect(`{"source":"GOOGLE"}`, 202); count != 0.0 {
		t.Errorf("다른 공급원까지 %v개", count)
	}
	if count := recollect(`{"source":"NAVER","series_keys":["`+naverKey("거절")+`"]}`, 202); count != 1.0 {
		t.Errorf("%v개", count)
	}
	w.collect()
	sameText(t, w.state(naverKey("거절")), "READY 0 1 2026-12-11")

	// 막힌 것은 전체를 다시 받을 때만 푼다.
	w.naver.failing[""] = http.StatusUnauthorized
	w.request(naverKey("새말"), quota.User)
	w.collect()
	sameText(t, status(0)[:13], "NAVER BLOCKED")
	recollect(`{"source":"NAVER","series_keys":["`+chip+`"]}`, 202)
	sameText(t, status(0)[:13], "NAVER BLOCKED")
	recollect(`{"source":"NAVER"}`, 202)
	sameText(t, status(0)[:8], "NAVER OK")

	for _, body := range []string{`{`, `{}`, `{"source":"YAHOO"}`, `{"source":"NAVER","series_keys":[]}`} {
		c.call(c.admin(), "POST", adminInterest+"/recollections", body, 400)
	}
	for _, token := range []string{c.valid("openid"), c.valid("internal")} {
		c.call(token, "GET", adminInterest+"/status", "", 403)
		c.call(token, "GET", adminInterest+"/failures", "", 403)
		c.call(token, "POST", adminInterest+"/recollections", `{"source":"NAVER"}`, 403)
	}
	c.call("", "GET", adminInterest+"/status", "", 401)
}
