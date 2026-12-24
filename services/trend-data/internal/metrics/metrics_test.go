package metrics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

type goldenRange struct{ Start, End string }

type goldenPoint struct {
	Date    string
	Covers  goldenRange
	Value   float64
	Average *float64
	YoY     *float64 `json:"yoy_percent"`
}

type golden struct {
	Input struct {
		Start, End string
		Values     []struct {
			Date  string
			Value float64
		}
		Weeks []struct {
			Start   string
			Value   float64
			Partial bool
		}
	}
	Expected struct {
		Range   goldenRange
		Missing []goldenRange
		Day     []struct {
			Date    string
			Average *float64
		}
		Week, Month []goldenPoint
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

// series는 정답 데이터의 입력을 저장하는 모양으로 바꾼다.
func (g *golden) series(t *testing.T) interest.Series {
	t.Helper()
	have := map[time.Time]float64{}
	step := 1
	var start, end time.Time
	if len(g.Input.Weeks) > 0 {
		step = 7
		for _, week := range g.Input.Weeks {
			if week.Partial {
				continue
			}
			end = date(t, week.Start)
			if start.IsZero() {
				start = end
			}
			have[end] = week.Value
		}
	} else {
		start, end = date(t, g.Input.Start), date(t, g.Input.End)
		for _, value := range g.Input.Values {
			have[date(t, value.Date)] = value.Value
		}
	}
	series := interest.Series{Start: start, Step: step}
	for day := start; !day.After(end); day = day.AddDate(0, 0, step) {
		if value, ok := have[day]; ok {
			series.Values = append(series.Values, &value)
		} else {
			series.Values = append(series.Values, nil)
		}
	}
	return series
}

func text(date time.Time) string { return date.Format(time.DateOnly) }

func toGolden(points []Point) []goldenPoint {
	result := []goldenPoint{}
	for _, p := range points {
		result = append(result, goldenPoint{text(p.Date), goldenRange{text(p.Start), text(p.End)}, p.Value, p.Average, p.YoY})
	}
	return result
}

func TestGolden(t *testing.T) {
	files, err := filepath.Glob("../../../../contracts/trend-data/testdata/indicators/*.json")
	if err != nil || len(files) != 6 {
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
			series := want.series(t)
			if got := (goldenRange{text(series.Start), text(series.End())}); got != want.Expected.Range {
				t.Errorf("range = %v, want %v", got, want.Expected.Range)
			}
			missing := []goldenRange{}
			for _, r := range Missing(series) {
				missing = append(missing, goldenRange{text(r.Start), text(r.End)})
			}
			compare(t, "missing", missing, want.Expected.Missing)
			compare(t, "week", toGolden(Calculate(Week, series)), want.Expected.Week)
			compare(t, "month", toGolden(Calculate(Month, series)), want.Expected.Month)

			days := Calculate(Day, series)
			if series.Step == 7 {
				// Google은 일로 물어도 주 값이고 지표는 없다.
				if len(days) != len(want.Expected.Week) || Resolution(Day, series) != Week {
					t.Fatalf("%d칸, 단위 %s", len(days), Resolution(Day, series))
				}
				for i, day := range days {
					if day.Value != want.Expected.Week[i].Value || day.Average != nil || day.YoY != nil {
						t.Fatalf("day[%d] = %+v", i, day)
					}
				}
				return
			}
			if len(days) != len(want.Expected.Day) || Resolution(Day, series) != Day {
				t.Fatalf("day %d칸, 정답 %d칸", len(days), len(want.Expected.Day))
			}
			for i, day := range days {
				expected := want.Expected.Day[i]
				if text(day.Date) != expected.Date || !reflect.DeepEqual(day.Average, expected.Average) ||
					day.Value != want.Input.Values[i].Value || day.YoY != nil {
					t.Fatalf("day[%d] = %+v, 정답 %+v", i, day, expected)
				}
			}
		})
	}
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
