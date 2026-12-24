package naver

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

func TestFetch(t *testing.T) {
	var sent map[string]any
	status, body := 200, `{"startDate":"2026-12-01","endDate":"2026-12-05","timeUnit":"date","results":[{"title":"반도체","keywords":["반도체"],
		"data":[{"period":"2026-12-01","ratio":81.25},{"period":"2026-12-03","ratio":100}]}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/search-trend/v1/search" ||
			r.Header.Get("X-NCP-APIGW-API-KEY-ID") != "id" || r.Header.Get("X-NCP-APIGW-API-KEY") != "key" {
			t.Errorf("요청이 문서와 다르다: %s %s %v", r.Method, r.URL.Path, r.Header)
		}
		content, _ := io.ReadAll(r.Body)
		sent = nil
		_ = json.Unmarshal(content, &sent)
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	defer server.Close()
	client := &Client{BaseURL: server.URL, KeyID: "id", Key: "key", HTTP: http.DefaultClient}
	fetch := func(device string, ages ...string) (int, error) {
		values, err := client.Fetch(t.Context(), interest.Key{Keyword: "반도체", Device: device, Gender: "all", Ages: ages},
			interest.Date(2026, 12, 1), interest.Date(2026, 12, 5))
		return len(values), err
	}

	if count, err := fetch("all"); err != nil || count != 2 {
		t.Fatalf("%d일, %v", count, err)
	}
	if text := fmt.Sprint(sent); text != "map[endDate:2026-12-05 keywordGroups:[map[groupName:반도체 keywords:[반도체]]] startDate:2026-12-01 timeUnit:date]" {
		t.Errorf("전체 조건은 보내지 않는다: %s", text)
	}
	if _, err := fetch("mo", "3", "4"); err != nil || sent["device"] != "mo" || fmt.Sprint(sent["ages"]) != "[3 4]" {
		t.Errorf("조건 %v, %v", sent, err)
	}

	result := func(data string) string { return `{"timeUnit":"date","results":[{"data":[` + data + `]}]}` }
	body = result("")
	if count, err := fetch("all"); err != nil || count != 0 {
		t.Errorf("검색이 없는 말: %d일, %v", count, err)
	}
	for name, broken := range map[string]string{
		"범위 밖의 날":   result(`{"period":"2026-12-06","ratio":100}`),
		"같은 날 두 번":  result(`{"period":"2026-12-01","ratio":100},{"period":"2026-12-01","ratio":100}`),
		"값이 없다":     result(`{"period":"2026-12-01"}`),
		"최고점이 없다":   result(`{"period":"2026-12-01","ratio":40}`),
		"100을 넘는다":  result(`{"period":"2026-12-01","ratio":100.1}`),
		"결과가 없다":    `{"timeUnit":"date","results":[]}`,
		"JSON이 아니다": `<html>`,
	} {
		body = broken
		if _, err := fetch("all"); err == nil {
			t.Errorf("%s: 받아들였다", name)
		}
	}
	for code, want := range map[int]error{400: interest.ErrInvalid, 401: interest.ErrBlocked, 429: interest.ErrBlocked} {
		status = code
		if _, err := fetch("all"); !errors.Is(err, want) {
			t.Errorf("HTTP %d: %v", code, err)
		}
	}
}
