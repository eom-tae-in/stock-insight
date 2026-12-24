//go:build integration

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

// fakeNaver는 문서의 응답 모양을 흉내 낸다. 일요일은 100, 나머지는 50이고 published 뒤의 날은 주지 않는다.
type fakeNaver struct {
	published time.Time
	quiet     map[string]time.Time // 이날부터 검색이 없는 말
	holes     []time.Time          // 네이버가 빠뜨린 날
	failing   map[string]int       // 이 상태로 실패하는 말. ""는 모든 말
	asked     []string
}

func (f *fakeNaver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StartDate, EndDate string
		KeywordGroups      []struct{ Keywords []string }
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	keyword := body.KeywordGroups[0].Keywords[0]
	f.asked = append(f.asked, keyword)
	for _, name := range []string{"", keyword} {
		if status := f.failing[name]; status != 0 {
			w.WriteHeader(status)
			_, _ = fmt.Fprint(w, `{"errMsg":"실패"}`)
			return
		}
	}
	start, _ := time.Parse(time.DateOnly, body.StartDate)
	end, _ := time.Parse(time.DateOnly, body.EndDate)
	quiet, isQuiet := f.quiet[keyword]
	data := []map[string]any{}
	for date := start; !date.After(end) && !date.After(f.published); date = date.AddDate(0, 0, 1) {
		if slices.ContainsFunc(f.holes, date.Equal) || (isQuiet && !date.Before(quiet)) {
			continue
		}
		ratio := 50.0
		if date.Weekday() == time.Sunday {
			ratio = 100
		}
		data = append(data, map[string]any{"period": date.Format(time.DateOnly), "ratio": ratio})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"startDate": body.StartDate, "endDate": body.EndDate, "timeUnit": "date",
		"results": []any{map[string]any{"title": keyword, "keywords": []string{keyword}, "data": data}},
	})
}

// fakeSerpAPI는 SerpApi 문서의 응답 모양과 사용량 계산을 흉내 낸다. 성공한 검색만 센다.
type fakeSerpAPI struct {
	now      *time.Time
	left     int
	renewsOn string
	status   int             // 0이 아니면 검색이 이것으로 실패한다
	unknown  map[string]bool // 결과가 없는 말
	lag      int             // 마지막 몇 주를 아직 주지 않는다
	searches int
	asked    []string
}

func (f *fakeSerpAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	answer := func(status int, body any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	switch {
	case query.Get("api_key") != "secret-key":
		answer(401, map[string]any{"error": "Invalid API key."})
		return
	case r.URL.Path == "/account.json":
		answer(200, map[string]any{"plan_searches_left": f.left, "plan_renewal_date": f.renewsOn})
		return
	}
	f.asked = append(f.asked, query.Get("q")+" "+query.Get("geo"))
	switch {
	case f.status != 0:
		answer(f.status, map[string]any{"error": "Service unavailable"})
		return
	case f.left <= 0:
		answer(429, map[string]any{"error": "Your account has run out of searches."})
		return
	}
	f.left--
	f.searches++
	if f.unknown[query.Get("q")] {
		answer(200, map[string]any{
			"search_metadata": map[string]any{"status": "Success"},
			"error":           "Google Trends hasn't returned any results for this query.",
		})
		return
	}
	today := interest.DateIn(*f.now, time.UTC)
	sunday := today.AddDate(0, 0, -int(today.Weekday())-7*f.lag)
	timeline := []any{}
	for i := 261; i >= 0; i-- {
		start := sunday.AddDate(0, 0, -7*i)
		value := 50 + i%50
		week := map[string]any{
			"date":      start.Format("Jan 2, 2006") + " – " + start.AddDate(0, 0, 6).Format("Jan 2, 2006"),
			"timestamp": "0",
			"values":    []any{map[string]any{"query": query.Get("q"), "value": fmt.Sprint(value), "extracted_value": value}},
		}
		if i == 0 && f.lag == 0 {
			week["partial_data"] = true
		}
		timeline = append(timeline, week)
	}
	answer(200, map[string]any{
		"search_metadata":    map[string]any{"status": "Success"},
		"interest_over_time": map[string]any{"timeline_data": timeline},
	})
}

func serve(t *testing.T, handler http.Handler) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}
