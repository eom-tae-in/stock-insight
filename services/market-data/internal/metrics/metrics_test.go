package metrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type goldenPoint struct {
	Date                   string
	Open, High, Low, Close float64
	Volume                 float64
	Average                *float64
	YoY                    *float64 `json:"yoy_percent"`
	Gap                    *float64 `json:"gap_percent"`
}

type goldenRange struct{ Start, End string }

type golden struct {
	Input struct {
		TradingDays []string `json:"trading_days"`
		Prices      []goldenPoint
	}
	Expected struct {
		Missing          []goldenRange
		Day, Week, Month []goldenPoint
	}
}

func date(t *testing.T, text string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.DateOnly, text)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestGolden(t *testing.T) {
	files, err := filepath.Glob("../../../../contracts/market-data/testdata/indicators/*.json")
	if err != nil || len(files) != 5 {
		t.Fatalf("정답 데이터 %d개, 오류 %v", len(files), err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var want golden
			if err := json.Unmarshal(content, &want); err != nil {
				t.Fatal(err)
			}
			var days []time.Time
			for _, day := range want.Input.TradingDays {
				days = append(days, date(t, day))
			}
			var prices []Price
			for _, p := range want.Input.Prices {
				prices = append(prices, Price{date(t, p.Date), p.Open, p.High, p.Low, p.Close, p.Volume, p.Close})
			}

			missing := []goldenRange{}
			for _, r := range Missing(days, prices) {
				missing = append(missing, goldenRange{r.Start.Format(time.DateOnly), r.End.Format(time.DateOnly)})
			}
			compare(t, "missing", missing, want.Expected.Missing)

			averages := []goldenPoint{}
			for _, point := range Calculate(Day, days, prices) {
				averages = append(averages, goldenPoint{Date: point.Date.Format(time.DateOnly), Average: point.Average})
			}
			compare(t, "day", averages, want.Expected.Day)
			compare(t, "week", toGolden(Calculate(Week, days, prices)), want.Expected.Week)
			compare(t, "month", toGolden(Calculate(Month, days, prices)), want.Expected.Month)
		})
	}
}

func toGolden(points []Point) []goldenPoint {
	result := []goldenPoint{}
	for _, p := range points {
		result = append(result, goldenPoint{
			p.Date.Format(time.DateOnly), p.Open, p.High, p.Low, p.Close, p.Volume, p.Average, p.YoY, p.Gap,
		})
	}
	return result
}

func compare[T any](t *testing.T, name string, got, want []T) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d칸, 정답 %d칸", name, len(got), len(want))
	}
	for i := range got {
		if !reflect.DeepEqual(got[i], want[i]) {
			a, _ := json.Marshal(got[i])
			b, _ := json.Marshal(want[i])
			t.Fatalf("%s[%d]\n계산 %s\n정답 %s", name, i, a, b)
		}
	}
}

func TestTradedClose(t *testing.T) {
	days := []time.Time{date(t, "2026-12-14"), date(t, "2026-12-15")}
	prices := []Price{{Date: days[0], Close: 10, TradedClose: 100}, {Date: days[1], Close: 11, TradedClose: 11}}
	if got := Calculate(Week, days, prices); len(got) != 1 || got[0].TradedClose != 11 {
		t.Errorf("주의 실제 종가는 마지막 거래일의 것이어야 한다: %+v", got)
	}
	if got := Calculate(Day, days, nil); len(got) != 0 {
		t.Errorf("가격이 없으면 칸도 없다: %+v", got)
	}
}
