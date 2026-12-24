package interest

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Seoul은 네이버 날짜와 "오늘"의 기준이다. 이미지에 시간대 파일이 없어 main이 time/tzdata를 넣는다.
var Seoul = mustLoad("Asia/Seoul")

func mustLoad(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

// Date는 시간이 없는 날짜를 만든다. 모든 날짜는 UTC 자정으로 다룬다.
func Date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// DateIn은 그 시간대에서 본 날짜다.
func DateIn(t time.Time, location *time.Location) time.Time {
	return Date(t.In(location).Date())
}

// Series는 이어진 칸의 값이다. 한 칸은 Step일이고, 공급원이 빠뜨린 칸은 nil이다.
type Series struct {
	Start  time.Time
	Step   int
	Values []*float64
}

// End는 마지막 칸의 마지막 날이다.
func (s Series) End() time.Time {
	return s.Start.AddDate(0, 0, len(s.Values)*s.Step-1)
}

// 공급원이 돌려준 실패의 종류. 나머지 오류는 잠시 뒤 다시 시도한다.
var (
	// ErrBlocked는 요청이 많거나 열쇠가 거절돼 다음 요청도 실패할 경우다.
	ErrBlocked = errors.New("공급원이 요청을 거절했다")
	// ErrExhausted는 공급원의 이번 기간 한도를 다 쓴 경우다.
	ErrExhausted = errors.New("공급원의 한도를 다 썼다")
	// ErrNoData는 공급원에 그 검색어의 데이터가 없는 경우다.
	ErrNoData = errors.New("공급원에 데이터가 없다")
	// ErrInvalid는 공급원이 요청의 내용을 받아들이지 않은 경우다.
	ErrInvalid = errors.New("공급원이 받지 않는 요청이다")
	// ErrNotCounted는 공급원이 사용량으로 세지 않은 실패다. 다른 오류와 함께 온다.
	ErrNotCounted = errors.New("사용량에 들어가지 않는다")
)

// NewHTTPClient는 공급원을 부르는 클라이언트다.
func NewHTTPClient() *http.Client {
	return &http.Client{Timeout: 90 * time.Second}
}

// Redact는 HTTP 오류에서 주소를 뺀다. 주소에 인증키가 들어 있을 수 있다.
func Redact(err error) error {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return fmt.Errorf("%s: %w", urlError.Op, urlError.Err)
	}
	return err
}
