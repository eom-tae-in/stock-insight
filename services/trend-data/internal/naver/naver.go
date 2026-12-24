// Package naver는 NAVER API HUB의 검색어 트렌드에서 일 단위 관심도를 받는다.
//
// 문서: https://api.ncloud-docs.com/docs/naver-api-hub-search-trend
package naver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

// DefaultBaseURL은 NAVER API HUB의 주소다.
const DefaultBaseURL = "https://naverapihub.apigw.ntruss.com"

const maxBodySize = 4 << 20

// Client는 네이버를 부른다. 한도와 부르는 간격은 쓰는 쪽이 지킨다.
type Client struct {
	BaseURL    string
	KeyID, Key string
	HTTP       *http.Client
}

type request struct {
	StartDate     string         `json:"startDate"`
	EndDate       string         `json:"endDate"`
	TimeUnit      string         `json:"timeUnit"`
	KeywordGroups []keywordGroup `json:"keywordGroups"`
	Device        string         `json:"device,omitempty"`
	Gender        string         `json:"gender,omitempty"`
	Ages          []string       `json:"ages,omitempty"`
}

type keywordGroup struct {
	GroupName string   `json:"groupName"`
	Keywords  []string `json:"keywords"`
}

// Fetch는 start부터 end까지 네이버가 값을 준 날만 돌려준다. 검색이 없던 날은 응답에 없다.
func (c *Client) Fetch(ctx context.Context, key interest.Key, start, end time.Time) (map[time.Time]float64, error) {
	// 한 요청에 여러 검색어를 넣으면 서로의 최고점에 맞춰지므로 하나씩 묻는다.
	content, err := json.Marshal(request{
		StartDate: start.Format(time.DateOnly), EndDate: end.Format(time.DateOnly), TimeUnit: "date",
		KeywordGroups: []keywordGroup{{key.Keyword, []string{key.Keyword}}},
		Device:        condition(key.Device), Gender: condition(key.Gender), Ages: key.Ages,
	})
	if err != nil {
		return nil, err
	}
	call, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/search-trend/v1/search", bytes.NewReader(content))
	if err != nil {
		return nil, err
	}
	call.Header.Set("Content-Type", "application/json")
	call.Header.Set("X-NCP-APIGW-API-KEY-ID", c.KeyID)
	call.Header.Set("X-NCP-APIGW-API-KEY", c.Key)
	response, err := c.HTTP.Do(call)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close() //nolint:errcheck // 읽기만 했다
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
	if err != nil {
		return nil, err
	}
	switch response.StatusCode {
	case http.StatusOK:
		return parse(body, start, end)
	case http.StatusBadRequest:
		return nil, fmt.Errorf("%w (HTTP 400): %s", interest.ErrInvalid, reason(body))
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests:
		return nil, fmt.Errorf("%w (HTTP %d): %s", interest.ErrBlocked, response.StatusCode, reason(body))
	default:
		return nil, fmt.Errorf("HTTP %d: %s", response.StatusCode, reason(body))
	}
}

func condition(value string) string {
	if value == "all" {
		return ""
	}
	return value
}

func parse(body []byte, start, end time.Time) (map[time.Time]float64, error) {
	var parsed struct {
		TimeUnit string `json:"timeUnit"`
		Results  []struct {
			Data []struct {
				Period string   `json:"period"`
				Ratio  *float64 `json:"ratio"`
			} `json:"data"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("응답이 JSON이 아니다: %w", err)
	}
	if len(parsed.Results) != 1 || parsed.TimeUnit != "date" {
		return nil, fmt.Errorf("응답의 결과가 %d개, 단위가 %q다", len(parsed.Results), parsed.TimeUnit)
	}
	values := make(map[time.Time]float64, len(parsed.Results[0].Data))
	peak := 0.0
	for _, item := range parsed.Results[0].Data {
		date, err := time.Parse(time.DateOnly, item.Period)
		if err != nil || date.Before(start) || date.After(end) {
			return nil, fmt.Errorf("응답의 날짜 %q가 잘못됐다", item.Period)
		}
		if _, twice := values[date]; twice || item.Ratio == nil || *item.Ratio < 0 || *item.Ratio > 100 {
			return nil, fmt.Errorf("%s의 값이 잘못됐다", item.Period)
		}
		values[date] = *item.Ratio
		peak = max(peak, *item.Ratio)
	}
	// 가장 높은 날이 늘 100이다. 아니면 일부만 온 것이다.
	if peak > 0 && peak < 99.99 {
		return nil, fmt.Errorf("가장 높은 값이 100이 아니라 %g다", peak)
	}
	return values, nil
}

// reason은 기록에 남길 만큼만 자른다.
func reason(body []byte) string {
	return string(bytes.ToValidUTF8(body[:min(len(body), 300)], nil))
}
