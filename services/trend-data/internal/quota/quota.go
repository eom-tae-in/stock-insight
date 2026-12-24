// Package quota는 공급원의 무료 한도를 쓰임새별로 나눈다(ADR-0010).
package quota

import (
	"slices"
	"time"

	"github.com/eom-tae-in/stock-insight/services/trend-data/internal/interest"
)

// 요청을 어디에 쓰는지. 저장소의 pool과 같다.
const (
	User      = "USER"      // 사용자가 새로 부탁한 시계열
	Discovery = "DISCOVERY" // 관계 찾기의 후보
	Refresh   = "REFRESH"   // 저장된 시계열의 갱신
	Check     = "CHECK"     // 네이버가 어느 날까지 냈는지 확인
)

// Pools는 모든 쓰임새다.
var Pools = []string{User, Discovery, Refresh, Check}

// Share는 여러 쓰임새가 함께 쓰는 몫이다.
type Share struct {
	Limit int
	Pools []string
}

// Plan은 공급원 하나의 한도다. Reserve는 공급원이 알려 준 남은 수에서 쓰지 않고 남기는 양이다.
type Plan struct {
	Shares  []Share
	Reserve int
}

// Period는 한도가 채워진 뒤 다시 채워질 때까지다. EndsOn은 들어가지 않는다.
type Period struct{ StartsOn, EndsOn time.Time }

// Month는 네이버의 기간이다. 한국 달력의 한 달로 본다.
func Month(now time.Time) Period {
	today := interest.DateIn(now, interest.Seoul)
	first := today.AddDate(0, 0, 1-today.Day())
	return Period{first, first.AddDate(0, 1, 0)}
}

// Allows는 pool로 한 번 더 불러도 되는지다. remaining은 공급원이 알려 준 남은 수이고 모르면 nil이다.
//
// 갱신은 지난 날수만큼만 쓴다. 한꺼번에 쓰면 월말에 모든 갱신이 멈춘다. 덜 쓴 날의 몫은 뒤로 넘어간다.
func (p Plan) Allows(pool string, used map[string]int, period Period, today time.Time, remaining *int) bool {
	if remaining != nil && *remaining <= p.Reserve {
		return false
	}
	for _, share := range p.Shares {
		if !slices.Contains(share.Pools, pool) {
			continue
		}
		total := 0
		for _, name := range share.Pools {
			total += used[name]
		}
		limit := share.Limit
		if pool == Refresh {
			days := daysBetween(period.StartsOn, period.EndsOn)
			passed := min(max(daysBetween(period.StartsOn, today)+1, 1), days)
			limit = (share.Limit*passed + days - 1) / days
		}
		return total < limit
	}
	return false
}

func daysBetween(from, to time.Time) int { return int(to.Sub(from) / (24 * time.Hour)) }
