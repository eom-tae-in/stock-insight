package llm

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// fake는 정해 둔 답을 주고, 받은 요청을 남긴다.
func fake(t *testing.T, status int, body string) (*Client, *map[string]any) {
	t.Helper()
	request := map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("요청이 다르다: %s %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		content, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(content, &request); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return New("key", option.WithBaseURL(server.URL)), &request
}

func answer(reason, text string) string {
	content, _ := json.Marshal(text)
	return fmt.Sprintf(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5","stop_reason":%q,
		"content":[{"type":"thinking","thinking":"","signature":"s"},{"type":"text","text":%s}],
		"usage":{"input_tokens":400,"output_tokens":300}}`, reason, content)
}

func TestSelect(t *testing.T) {
	client, request := fake(t, 200, answer("end_turn", `{"candidates":[" HBM ","hbm","","AI  반도체","`+strings.Repeat("가", 101)+`"]}`))
	names, cost, err := client.Select(t.Context(), Keywords, "엔비디아")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"HBM", "AI 반도체"}; !slices.Equal(names, want) {
		t.Errorf("후보 = %q, want %q", names, want)
	}
	if want := int64(400*100 + 300*500); cost != want {
		t.Errorf("든 돈 = %d, want %d", cost, want)
	}

	// 종목명 말고는 아무것도 보내지 않는다.
	sent := *request
	messages, _ := json.Marshal(sent["messages"])
	if want := `[{"content":[{"text":"엔비디아","type":"text"}],"role":"user"}]`; string(messages) != want {
		t.Errorf("보낸 말 = %s", messages)
	}
	if sent["model"] != "claude-haiku-5-5" || sent["metadata"] != nil {
		t.Errorf("요청 = %v", sent)
	}
	system, _ := json.Marshal(sent["system"])
	if len(system) > maxInput {
		t.Errorf("지시가 %d바이트라 미리 세는 값보다 많이 들 수 있다", len(system))
	}
}

func TestSelectKeepsTwenty(t *testing.T) {
	list := make([]string, 30)
	for i := range list {
		list[i] = fmt.Sprintf(`"T%d"`, i)
	}
	client, _ := fake(t, 200, answer("end_turn", `{"candidates":[`+strings.Join(list, ",")+`]}`))
	names, _, err := client.Select(t.Context(), Tickers, "비만치료제")
	if err != nil || len(names) != 20 || names[19] != "T19" {
		t.Errorf("후보 %d개, %v", len(names), err)
	}
}

func TestSelectFailures(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		body    string
		refused bool
		cost    int64
	}{
		"거절":        {200, answer("refusal", ""), true, 190_000},
		"잘린 답":      {200, answer("max_tokens", `{"candidates":["HB`), false, 190_000},
		"모양이 다른 답":  {200, answer("schema_enforcement_failed", "HBM"), false, 190_000},
		"JSON이 아님":  {200, answer("end_turn", "HBM"), false, 190_000},
		"바쁨":        {529, `{"type":"error","error":{"type":"overloaded_error","message":"busy"}}`, false, 0},
		"열쇠가 틀림":    {401, `{"type":"error","error":{"type":"authentication_error","message":"no"}}`, false, 0},
		"읽을 수 없는 답": {200, `{`, false, MaxCost},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := fake(t, test.status, test.body)
			names, cost, err := client.Select(t.Context(), Keywords, "엔비디아")
			if err == nil || names != nil || errors.Is(err, ErrRefused) != test.refused || cost != test.cost {
				t.Errorf("Select = %v, %d, %v", names, cost, err)
			}
		})
	}
}
