// Package nasdaq은 Nasdaq Trader의 미국 상장 종목 목록을 읽는다.
// 파일의 칸은 https://www.nasdaqtrader.com/trader.aspx?id=symboldirdefs 에 있다.
package nasdaq

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
)

// DefaultBaseURL은 목록 파일이 있는 곳이다.
const DefaultBaseURL = "https://www.nasdaqtrader.com/dynamic/SymDir"

const maxBodySize = 16 << 20

// 거래소 글자와 약속서의 시장 이름.
var exchanges = map[string]string{"A": "AMEX", "N": "NYSE", "P": "NYSE_ARCA", "Z": "CBOE", "V": "IEX", "F": "TXSE"}

// Client는 목록 파일 두 개를 받는다.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// Fetch는 테스트 종목, 워런트, 유닛, 권리를 뺀 전체 목록이다.
func (c *Client) Fetch(ctx context.Context) ([]market.Instrument, error) {
	var all []market.Instrument
	for _, file := range []string{"nasdaqlisted.txt", "otherlisted.txt"} {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/"+file, nil)
		if err != nil {
			return nil, err
		}
		response, err := c.HTTP.Do(request)
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(io.LimitReader(response.Body, maxBodySize))
		_ = response.Body.Close()
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: HTTP %d", file, response.StatusCode)
		}
		instruments, err := parse(string(content))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		all = append(all, instruments...)
	}
	return all, nil
}

func parse(content string) ([]market.Instrument, error) {
	reader := csv.NewReader(strings.NewReader(content))
	reader.Comma = '|'
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	// 마지막 줄이 있어야 끝까지 받은 것이다.
	if len(rows) < 3 || !strings.HasPrefix(rows[len(rows)-1][0], "File Creation Time") {
		return nil, errors.New("파일이 중간에 끊겼다")
	}
	header := rows[0]
	column := func(row []string, names ...string) string {
		for _, name := range names {
			if i := slices.Index(header, name); i >= 0 && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}
	for _, required := range []string{"Security Name", "Test Issue", "ETF"} {
		if !slices.Contains(header, required) {
			return nil, fmt.Errorf("%s 칸이 없다", required)
		}
	}
	nasdaqListed := slices.Contains(header, "Symbol")

	var instruments []market.Instrument
	for _, row := range rows[1 : len(rows)-1] {
		symbol, name := column(row, "Symbol", "ACT Symbol"), column(row, "Security Name")
		etf := column(row, "ETF") == "Y"
		if symbol == "" || name == "" || column(row, "Test Issue") != "N" || (!etf && isDerivative(symbol, name, nasdaqListed)) {
			continue
		}
		exchange := "NASDAQ"
		if !nasdaqListed {
			var known bool
			if exchange, known = exchanges[column(row, "Exchange")]; !known {
				// 새 거래소 하나 때문에 목록 전체가 멈추거나 옮겨 간 종목이 상장 폐지로 보이지 않게 한다.
				slog.Warn("unknown us exchange", "code", column(row, "Exchange"), "symbol", symbol)
				exchange = "OTHER"
			}
		}
		kind := market.Stock
		switch {
		case etn.MatchString(name):
			kind = market.ETN
		case etf:
			kind = market.ETF
		}
		shown, english := displayName(name), ""
		if korean, ok := koreanNames[symbol]; ok {
			shown, english = korean, shown
		}
		instruments = append(instruments, market.Instrument{
			SeriesKey:    "US|" + symbol,
			Kind:         kind,
			Ticker:       symbol,
			Name:         shown,
			EnglishName:  english,
			SourceSymbol: yahooSymbol(symbol),
			Market:       exchange,
			Leveraged:    kind != market.Stock && isLeveraged(name),
		})
	}
	return instruments, nil
}

var (
	etn         = regexp.MustCompile(`(?i)\bETNs?\b|exchange[- ]traded notes?\b`)
	commonStock = regexp.MustCompile(`(?i)\s+(?:-\s+)?common stock$`)

	multiple   = regexp.MustCompile(`(?i)(?:^|[^0-9.])-?(?:1\.\d+|[2-9](?:\.\d+)?)X\b|-1X\b`)
	direction  = regexp.MustCompile(`(?i)\bleveraged\b|\binverse\b|\bultrapro\b|\bultrashort\b|\bdaily\b.*\b(?:bull|bear)\b`)
	proShares  = regexp.MustCompile(`(?i)^proshares (?:ultra|short)\b`)
	otherRight = regexp.MustCompile(`\.(?:W|WS|U|R|RT)(?:\.[A-Z]+)?$`)
)

// isDerivative는 워런트, 유닛, 권리다. 이름만 보면 "Common Units"인 조합이나 회사 이름까지 걸리므로
// 종목 코드의 꼬리와 이름을 함께 본다.
func isDerivative(symbol, name string, nasdaqListed bool) bool {
	lower := strings.ToLower(name)
	if strings.Contains(lower, "common unit") {
		return false
	}
	word := strings.Contains(lower, "warrant") || strings.Contains(lower, "unit") || strings.Contains(lower, "right")
	if nasdaqListed {
		return word && len(symbol) >= 5 && strings.ContainsRune("WURZ", rune(symbol[len(symbol)-1]))
	}
	return word && otherRight.MatchString(symbol)
}

func isLeveraged(name string) bool {
	return multiple.MatchString(name) || direction.MatchString(name) || proShares.MatchString(name)
}

// displayName은 "Apple Inc. - Common Stock"을 "Apple Inc."로 줄인다. 다른 종류는 구분해야 하므로 남긴다.
func displayName(name string) string {
	return commonStock.ReplaceAllString(name, "")
}

// yahooSymbol은 BRK.B를 BRK-B로, BAC$L(우선주)을 BAC-PL로 바꾼다.
func yahooSymbol(symbol string) string {
	return strings.NewReplacer("$", "-P", ".", "-").Replace(symbol)
}
