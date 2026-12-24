// Package serpapi는 SerpApi에서 Google Trends의 주 단위 관심도와 남은 사용량을 받는다.
//
// 문서: https://serpapi.com/google-trends-api, https://serpapi.com/account-api
package serpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

// DefaultBaseURL은 SerpApi의 주소다.
const DefaultBaseURL = "https://serpapi.com"

const (
	maxBodySize = 16 << 20
	// 5년은 약 261주다. 이보다 적으면 일부만 온 것이다.
	fewestWeeks = 250
)

// Client는 SerpApi를 부른다. 한도와 부르는 간격은 쓰는 쪽이 지킨다.
type Client struct {
	BaseURL, Key string
	HTTP         *http.Client
	Now          func() time.Time
}

// Account는 이번 기간에 남은 검색 수와 다시 채워지는 날이다.
type Account struct {
	Remaining int
	RenewsOn  time.Time
}

// Account는 사용량에 들어가지 않는 조회다.
func (c *Client) Account(ctx context.Context) (*Account, error) {
	body, err := c.get(ctx, "/account.json", url.Values{})
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Remaining *int   `json:"plan_searches_left"`
		RenewsOn  string `json:"plan_renewal_date"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("계정 응답이 JSON이 아니다: %w", err)
	}
	renewsOn, err := time.Parse(time.DateOnly, parsed.RenewsOn)
	if err != nil || parsed.Remaining == nil {
		return nil, errors.New("계정 응답에 남은 수나 갱신일이 없다")
	}
	return &Account{*parsed.Remaining, renewsOn}, nil
}

// Fetch는 최근 5년의 끝난 주를 돌려준다. 첫날은 일요일이다.
func (c *Client) Fetch(ctx context.Context, key interest.Key) (*interest.Series, error) {
	query := url.Values{
		"engine": {"google_trends"}, "data_type": {"TIMESERIES"}, "q": {key.Keyword},
		"date": {"today 5-y"}, "tz": {"0"}, "hl": {"en"},
	}
	if key.Geo != "WW" {
		query.Set("geo", key.Geo)
	}
	body, err := c.get(ctx, "/search.json", query)
	if err != nil {
		return nil, err
	}
	return parse(body, interest.DateIn(c.Now(), time.UTC))
}

func (c *Client) get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	query.Set("api_key", c.Key)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return nil, interest.Redact(err)
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, interest.Redact(err)
	}
	defer response.Body.Close() //nolint:errcheck // 읽기만 했다
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
	if err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusOK {
		return body, nil
	}
	var failure struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(body, &failure)
	kind := errors.New("SerpApi 오류")
	switch response.StatusCode {
	case http.StatusBadRequest:
		kind = interest.ErrInvalid
	case http.StatusUnauthorized, http.StatusForbidden:
		kind = interest.ErrBlocked
	case http.StatusTooManyRequests:
		kind = interest.ErrBlocked
		if strings.Contains(failure.Error, "run out of searches") {
			kind = interest.ErrExhausted
		}
	}
	// 성공한 검색만 사용량에 들어간다. 오류의 글에 열쇠가 들어 있을 수 있어 지운다.
	return nil, fmt.Errorf("%w (HTTP %d): %s; %w", kind, response.StatusCode,
		strings.ReplaceAll(failure.Error, c.Key, "***"), interest.ErrNotCounted)
}

type week struct {
	start   time.Time
	value   float64
	partial bool
}

func parse(body []byte, today time.Time) (*interest.Series, error) {
	var parsed struct {
		Metadata struct {
			Status string `json:"status"`
		} `json:"search_metadata"`
		Error    string `json:"error"`
		Interest struct {
			Timeline []struct {
				Date    string `json:"date"`
				Partial bool   `json:"partial_data"`
				Values  []struct {
					Value *float64 `json:"extracted_value"`
				} `json:"values"`
			} `json:"timeline_data"`
		} `json:"interest_over_time"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("응답이 JSON이 아니다: %w", err)
	}
	if parsed.Metadata.Status == "Success" && strings.Contains(parsed.Error, "hasn't returned any results") {
		return nil, interest.ErrNoData
	}
	if parsed.Metadata.Status != "Success" || parsed.Error != "" {
		return nil, fmt.Errorf("SerpApi 상태 %q: %s", parsed.Metadata.Status, parsed.Error)
	}
	weeks := make([]week, 0, len(parsed.Interest.Timeline))
	for _, item := range parsed.Interest.Timeline {
		start, end, err := parseWeek(item.Date)
		if err != nil {
			return nil, err
		}
		if len(item.Values) != 1 || item.Values[0].Value == nil || *item.Values[0].Value < 0 || *item.Values[0].Value > 100 {
			return nil, fmt.Errorf("%s의 값이 잘못됐다", item.Date)
		}
		// 표시가 빠져도 토요일이 지나지 않은 주는 끝난 주가 아니다.
		saturday := start.AddDate(0, 0, 6)
		partial := item.Partial || !saturday.Before(today)
		if start.Weekday() != time.Sunday || (!partial && !end.Equal(saturday)) {
			return nil, fmt.Errorf("일요일에 시작하는 주가 아니다: %q", item.Date)
		}
		weeks = append(weeks, week{start, *item.Values[0].Value, partial})
	}
	for len(weeks) > 0 && weeks[len(weeks)-1].partial {
		weeks = weeks[:len(weeks)-1]
	}
	if len(weeks) < fewestWeeks {
		return nil, fmt.Errorf("끝난 주가 %d개뿐이다", len(weeks))
	}
	series := &interest.Series{Start: weeks[0].start, Step: 7}
	for _, current := range weeks {
		next := series.Start.AddDate(0, 0, 7*len(series.Values))
		if current.start.Before(next) {
			return nil, fmt.Errorf("주의 순서가 잘못됐다: %s", current.start.Format(time.DateOnly))
		}
		for ; next.Before(current.start); next = next.AddDate(0, 0, 7) {
			series.Values = append(series.Values, nil)
		}
		if current.partial {
			series.Values = append(series.Values, nil)
			continue
		}
		series.Values = append(series.Values, &current.value)
	}
	return series, nil
}

// "Jun 6 – 12, 2021", "May 30 – Jun 5, 2021", "Dec 27, 2020 – Jan 2, 2021"
var weekText = regexp.MustCompile(`^([A-Z][a-z]{2}) (\d{1,2})(?:, (\d{4}))? – (?:([A-Z][a-z]{2}) )?(\d{1,2}), (\d{4})$`)

// parseWeek는 표시용 날짜를 읽는다. 함께 오는 timestamp는 시간대에 따라 하루 이틀 어긋나 쓰지 않는다.
func parseWeek(text string) (start, end time.Time, err error) {
	// 날짜 사이의 빈칸은 좁은 빈칸(U+2009, U+202F)일 때가 있다.
	parts := weekText.FindStringSubmatch(strings.Join(strings.Fields(text), " "))
	if parts == nil {
		return start, end, fmt.Errorf("주 단위 날짜가 아니다: %q", text)
	}
	startYear, endMonth := parts[3], parts[4]
	if startYear == "" {
		startYear = parts[6]
	}
	if endMonth == "" {
		endMonth = parts[1]
	}
	start, startErr := time.Parse("Jan 2 2006", parts[1]+" "+parts[2]+" "+startYear)
	end, endErr := time.Parse("Jan 2 2006", endMonth+" "+parts[5]+" "+parts[6])
	return start, end, errors.Join(startErr, endErr)
}
