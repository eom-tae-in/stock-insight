package store

import (
	"testing"

	"github.com/eom-tae-in/stock-insight/services/market-data/internal/market"
)

func TestClassify(t *testing.T) {
	shares := func(ratio float64) *float64 { return &ratio }
	tests := []struct {
		name, kind       string
		close, base      float64
		shares           *float64
		wantKind, state  string
		wantFrom, wantTo float64
	}{
		{"카카오 1:5", market.Stock, 558000, 112000, shares(443809305.0 / 88761861), "SPLIT", "APPLIED", 1, 5},
		{"3주를 2주로", market.Stock, 2000, 3000, shares(2.0 / 3), "SPLIT", "APPLIED", 3, 2},
		{"단주가 생긴 병합", market.Stock, 500, 5000, shares(100000.0 / 1000007), "SPLIT", "APPLIED", 10, 1},
		{"50주를 1주로", market.Stock, 100, 5000, shares(0.02), "SPLIT", "APPLIED", 50, 1},
		{"무상증자 권리락", market.Stock, 10000, 5000, shares(1), "RIGHTS", "APPLIED", 1, 2},
		{"주식 수가 조금 바뀐 날의 권리락", market.Stock, 10000, 9500, shares(1.02), "RIGHTS", "APPLIED", 1, 1.052632},
		{"인적 분할", market.Stock, 10000, 14000, shares(0.6), "UNKNOWN", "REVIEW", 1, 0.714286},
		{"이유 없이 오른 기준가", market.Stock, 10000, 12000, shares(1), "UNKNOWN", "REVIEW", 1, 0.833333},
		{"ETF 분할", market.ETF, 40015, 20010, nil, "SPLIT", "APPLIED", 1, 2},
		{"ETN 병합", market.ETN, 500, 5000, nil, "SPLIT", "APPLIED", 10, 1},
		{"ETF 분배금", market.ETF, 10000, 9950, nil, "", "", 0, 0},
		{"정수가 아닌 ETF", market.ETF, 10000, 7000, nil, "UNKNOWN", "REVIEW", 1, 1.428571},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, state, from, to, _ := classify(tt.kind, tt.close, tt.base, tt.shares)
			if kind != tt.wantKind || state != tt.state || from != tt.wantFrom || to != tt.wantTo {
				t.Errorf("%s %s %g:%g, want %s %s %g:%g", kind, state, from, to, tt.wantKind, tt.state, tt.wantFrom, tt.wantTo)
			}
		})
	}
}
