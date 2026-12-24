package market

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// 공급원이 돌려준 실패의 종류. 나머지 오류는 잠시 뒤 다시 시도한다.
var (
	// ErrRejected는 열쇠가 없거나 틀려 사람이 고쳐야 하는 경우다.
	ErrRejected = errors.New("provider rejected the credentials")
	// ErrBlocked는 요청이 많아 막힌 경우다.
	ErrBlocked = errors.New("provider is blocking requests")
	// ErrUnknownSymbol은 공급원에 그 종목이 없는 경우다.
	ErrUnknownSymbol = errors.New("provider does not know the symbol")
)

// NewHTTPClient는 공급원을 부르는 클라이언트다.
func NewHTTPClient() *http.Client {
	return &http.Client{Timeout: 60 * time.Second}
}

// Redact는 HTTP 오류에서 주소를 뺀다. 주소에 인증키가 들어 있을 수 있다.
func Redact(err error) error {
	var urlError *url.Error
	if errors.As(err, &urlError) {
		return fmt.Errorf("%s: %w", urlError.Op, urlError.Err)
	}
	return err
}
