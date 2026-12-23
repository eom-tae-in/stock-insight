/**
 * 옛 앱(services/web/src/lib)에서 그대로 옮긴 계산식. 정답 데이터의 비교 기준이라 고치지 않는다.
 * 옛 앱의 코드가 바뀌거나 지워져도 기준이 남도록 사본으로 둔다(ADR-0024).
 */
export function calculateMA13(prices: { close: number }[]): (number | null)[] {
  return prices.map((_, i) => {
    if (i < 12) return null
    const window = prices.slice(i - 12, i + 1)
    const sum = window.reduce((acc, point) => acc + point.close, 0)
    return Math.round((sum / window.length) * 100) / 100
  })
}

function yoy(current: number | null, past: number | null) {
  if (current == null || past == null || past === 0) return null
  return Math.round(((current - past) / past) * 100 * 100) / 100
}

/** 65주의 13주 평균 가운데 마지막 값과 52주 전 값을 비교한다. */
export function calculateTrendsYoY(averages: (number | null)[]) {
  if (averages.length < 65) return null
  return yoy(averages[averages.length - 1], averages[averages.length - 53])
}

export function calculateWeeklyYoY(prices: { close: number }[]) {
  const averages = calculateMA13(prices)
  return averages.map((current, i) =>
    yoy(current, i >= 52 ? averages[i - 52] : null)
  )
}

export function percentageChange(
  current: number | undefined,
  previous: number | undefined
) {
  if (
    current === undefined ||
    previous === undefined ||
    !Number.isFinite(current) ||
    !Number.isFinite(previous) ||
    previous <= 0
  )
    return null
  return ((current - previous) / previous) * 100
}
