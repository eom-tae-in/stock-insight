package tracing

import (
	"bytes"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 실제로 보내는 길을 따라가 본다. 앞 서비스가 남기기로 한 요청만 보내고, 번호는 늘 다음 서비스로 넘긴다.
func TestTracing(t *testing.T) {
	const kept, dropped = "11111111111111111111111111111111", "22222222222222222222222222222222"
	var sent bytes.Buffer
	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(&sent, r.Body)
	}))
	defer collector.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", collector.URL+"/v1/traces")
	stop, err := Start(t.Context(), "check")
	if err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	logger := slog.New(LogHandler{slog.NewJSONHandler(&logs, nil)}).With("service", "check")
	passed := map[string]string{}
	next := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		passed[r.URL.Path] = r.Header.Get("traceparent")
	}))
	defer next.Close()
	client := &http.Client{Transport: Transport()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/{name}", func(_ http.ResponseWriter, r *http.Request) {
		logger.InfoContext(r.Context(), "received")
		request, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, next.URL+"/"+r.PathValue("name"), nil)
		response, err := client.Do(request)
		if err != nil {
			t.Error(err)
			return
		}
		_ = response.Body.Close()
	})
	for path, parent := range map[string]string{
		"/api/kept": "00-" + kept + "-1111111111111111-01", "/api/dropped": "00-" + dropped + "-1111111111111111-00", "/api/alone": "",
	} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("traceparent", parent)
		Handler(mux).ServeHTTP(httptest.NewRecorder(), request)
	}
	stop()

	for path, want := range map[string]string{"/kept": "00-" + kept, "/dropped": "00-" + dropped, "/alone": "00-"} {
		if !strings.HasPrefix(passed[path], want) {
			t.Errorf("%s가 넘긴 번호 = %q", path, passed[path])
		}
	}
	if !strings.HasSuffix(passed["/alone"], "-00") {
		t.Errorf("혼자 추적을 시작했다: %q", passed["/alone"])
	}
	for id, want := range map[string]bool{kept: true, dropped: false} {
		raw, _ := hex.DecodeString(id)
		if got := bytes.Contains(sent.Bytes(), raw); got != want {
			t.Errorf("%s를 보냈는가 = %v", id, got)
		}
		if !strings.Contains(logs.String(), `"trace_id":"`+id) {
			t.Errorf("로그에 %s가 없다: %s", id, logs.String())
		}
	}
	if !bytes.Contains(sent.Bytes(), []byte("GET /api/{name}")) || bytes.Contains(sent.Bytes(), []byte("alone")) {
		t.Errorf("보낸 것이 다르다: %q", sent.String())
	}
}
