package serpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

func TestParseWeek(t *testing.T) {
	for text, want := range map[string]string{
		"Jun 6 – 12, 2021":                  "2021-06-06 2021-06-12", // SerpApi 문서의 예
		"May 30 – Jun 5, 2021":              "2021-05-30 2021-06-05",
		"Dec 27, 2020 – Jan 2, 2021":        "2020-12-27 2021-01-02",
		"Jun 6\u2009–\u200912,\u202f2021":   "2021-06-06 2021-06-12",
		"Jun 2021":                          "",
		"Jun 6, 2021":                       "",
		"Jun 31 – Jul 6, 2021":              "",
		"2021-06-06":                        "",
		"Jun 6 – 12, 2021 at 3:00 PM (UTC)": "",
	} {
		start, end, err := parseWeek(text)
		got := ""
		if err == nil {
			got = start.Format(time.DateOnly) + " " + end.Format(time.DateOnly)
		}
		if got != want {
			t.Errorf("%q = %q, %v", text, got, err)
		}
	}
}

type item map[string]any

// timeline은 last에 시작하는 주까지 5년치 응답이다.
func timeline(last time.Time, count int) []item {
	items := make([]item, count)
	for i := range items {
		start := last.AddDate(0, 0, 7*(i-count+1))
		items[i] = item{
			"date":   fmt.Sprintf("%s – %s", start.Format("Jan 2, 2006"), start.AddDate(0, 0, 6).Format("Jan 2, 2006")),
			"values": []item{{"query": "nvidia", "value": "50", "extracted_value": 50}},
		}
	}
	return items
}

func response(items []item) []byte {
	body, _ := json.Marshal(item{"search_metadata": item{"status": "Success"}, "interest_over_time": item{"timeline_data": items}})
	return body
}

func TestParse(t *testing.T) {
	sunday, today := interest.Date(2026, 12, 20), interest.Date(2026, 12, 24)
	good := timeline(sunday, 262)
	series, err := parse(response(good), today)
	if err != nil {
		t.Fatal(err)
	}
	// 표시가 없어도 끝나지 않은 20일의 주는 버린다.
	if len(series.Values) != 261 || !series.End().Equal(interest.Date(2026, 12, 19)) || series.Start.Weekday() != time.Sunday {
		t.Errorf("%d주, %s", len(series.Values), series.End())
	}

	flagged := timeline(sunday, 262)
	flagged[260]["partial_data"] = true
	flagged[100]["partial_data"] = true
	flagged = append(flagged[:50], flagged[51:]...)
	series, err = parse(response(flagged), today)
	if err != nil {
		t.Fatal(err)
	}
	if !series.End().Equal(interest.Date(2026, 12, 12)) || series.Values[50] != nil || series.Values[100] != nil || series.Values[51] == nil {
		t.Errorf("미완성 주와 빠진 주를 비우지 않았다: %s", series.End())
	}

	broken := map[string]func([]item) []item{
		"주가 적다":     func(items []item) []item { return items[100:] },
		"값이 없다":     func(items []item) []item { items[3]["values"] = []item{}; return items },
		"값이 크다":     func(items []item) []item { items[3]["values"] = []item{{"extracted_value": 101}}; return items },
		"순서가 다르다":   func(items []item) []item { items[3], items[4] = items[4], items[3]; return items },
		"월 단위다":     func(items []item) []item { items[3]["date"] = "Jun 2021"; return items },
		"월요일에 시작한다": func([]item) []item { return timeline(sunday.AddDate(0, 0, 1), 262) },
	}
	for name, change := range broken {
		if _, err := parse(response(change(timeline(sunday, 262))), today); err == nil {
			t.Errorf("%s: 받아들였다", name)
		}
	}
}

func TestFailures(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		want    error
		counted bool
	}{
		{"결과 없음", 200, `{"search_metadata":{"status":"Success"},"error":"Google Trends hasn't returned any results for this query."}`, interest.ErrNoData, true},
		{"한도 소진", 429, `{"error":"Your account has run out of searches."}`, interest.ErrExhausted, false},
		{"시간당 한도", 429, `{"error":"You have exceeded your hourly limit."}`, interest.ErrBlocked, false},
		{"틀린 열쇠", 401, `{"error":"Invalid API key: secret-key"}`, interest.ErrBlocked, false},
		{"틀린 요청", 400, `{"error":"Unsupported value"}`, interest.ErrInvalid, false},
		{"서버 오류", 503, `<html>`, interest.ErrNotCounted, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = fmt.Fprint(w, tt.body)
			}))
			defer server.Close()
			client := &Client{BaseURL: server.URL, Key: "secret-key", HTTP: http.DefaultClient, Now: time.Now}
			_, err := client.Fetch(t.Context(), interest.Key{Keyword: "a", Geo: "US"})
			if !errors.Is(err, tt.want) || errors.Is(err, interest.ErrNotCounted) == tt.counted || strings.Contains(err.Error(), "secret-key") {
				t.Errorf("err = %v", err)
			}
		})
	}
	client := &Client{BaseURL: "http://127.0.0.1:1", Key: "secret-key", HTTP: http.DefaultClient, Now: time.Now}
	if _, err := client.Account(t.Context()); err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("연결 오류에 열쇠가 들어 있다: %v", err)
	}
}
