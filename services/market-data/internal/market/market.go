// Package market은 공급원과 저장소가 함께 쓰는 종목과 가격의 모양을 정한다.
package market

import (
	"math"
	"strings"
	"time"
)

// 종목의 종류.
const (
	Stock = "STOCK"
	ETF   = "ETF"
	ETN   = "ETN"
	Index = "INDEX"
)

// 거래일 달력.
const (
	KR = "KR"
	US = "US"
)

// 날짜의 기준이 되는 시간대. 이미지에 시간대 파일이 없어 main이 time/tzdata를 넣는다.
var (
	Seoul   = mustLoad("Asia/Seoul")
	NewYork = mustLoad("America/New_York")
)

func mustLoad(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

// Instrument는 종목 목록의 한 줄이다.
type Instrument struct {
	SeriesKey    string
	Kind         string
	Ticker       string
	Name         string
	EnglishName  string // Name이 한글 이름일 때만 있다. 영문으로도 찾게 한다
	SourceSymbol string
	Market       string
	Leveraged    bool
	MarketCap    *float64
}

// SearchNames는 찾을 때 쓰는 이름을 |로 이은 것이다. 이름마다 처음부터 맞는지 볼 수 있게 나눈다.
func (i Instrument) SearchNames() string {
	if i.EnglishName == "" {
		return SearchName(i.Name)
	}
	return SearchName(i.Name) + "|" + SearchName(i.EnglishName)
}

// Bar는 하루의 가격이다. Halted면 거래가 없던 날이고 Close는 멈추기 전 종가다.
type Bar struct {
	Date                   time.Time
	Open, High, Low, Close float64
	Volume                 float64
	Halted                 bool
	TradingValue           *float64
	Change                 *float64
	ListedShares           *float64
}

// Split은 From주가 To주로 바뀌어 Date부터 새 가격으로 거래된 것이다.
type Split struct {
	Date     time.Time
	From, To float64
}

// Date는 시간이 없는 날짜를 만든다. 모든 날짜는 UTC 자정으로 다룬다.
func Date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// DateIn은 그 시간대에서 본 날짜다.
func DateIn(t time.Time, location *time.Location) time.Time {
	return Date(t.In(location).Date())
}

// IsWeekday는 월요일부터 금요일까지다.
func IsWeekday(date time.Time) bool {
	return date.Weekday() != time.Saturday && date.Weekday() != time.Sunday
}

// SearchName은 띄어쓰기와 대소문자를 무시하고 찾기 위한 이름이다.
func SearchName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), ""))
}

// Round4는 분할로 나눈 가격을 소수 넷째 자리로 맞춘다. 되돌리는 계산에서 생기는 꼬리를 없앤다.
func Round4(value float64) float64 {
	return math.Round(value*10000) / 10000
}
