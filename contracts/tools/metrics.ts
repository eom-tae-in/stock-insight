/**
 * 정답 데이터를 만드는 기준 계산.
 *
 * 평균, 전년 대비, 괴리의 식은 옛 구현(src/lib)을 그대로 불러 쓴다.
 * 여기서 새로 정하는 것은 주와 달을 묶는 방법과 빈 값 규칙(ADR-0009, ADR-0023)뿐이다.
 */
import { calculateMA13, calculateTrendsYoY } from '@/lib/indicators'
import { percentageChange } from '@/lib/insights/stock'

export interface DailyPrice {
  date: string
  open: number
  high: number
  low: number
  close: number
  volume: number
}
export interface PriceInput {
  /** 이 종목이 거래될 수 있었던 날. 마지막 데이터 뒤의 예정일도 넣는다 */
  trading_days: string[]
  prices: DailyPrice[]
}
export interface NaverInput {
  start: string
  end: string
  values: { date: string; value: number }[]
}
export interface GoogleInput {
  /** start는 일요일 */
  weeks: { start: string; value: number; partial: boolean }[]
}
interface Range {
  start: string
  end: string
}
type Unit = 'week' | 'month'

const DAY = 86_400_000
export const addDays = (date: string, days: number) =>
  new Date(Date.parse(date) + days * DAY).toISOString().slice(0, 10)
const mondayOf = (date: string) =>
  addDays(date, -((new Date(date).getUTCDay() + 6) % 7))
const labelOf = (unit: Unit, date: string) =>
  unit === 'week' ? mondayOf(date) : `${date.slice(0, 7)}-01`
const lastDayOf = (unit: Unit, label: string) =>
  unit === 'week'
    ? addDays(label, 6)
    : new Date(Date.UTC(+label.slice(0, 4), +label.slice(5, 7), 0))
        .toISOString()
        .slice(0, 10)
const yearBefore = (unit: Unit, label: string) =>
  unit === 'week'
    ? addDays(label, -364)
    : `${+label.slice(0, 4) - 1}${label.slice(4)}`

export const round2 = (value: number) => Math.round(value * 100) / 100

/** 끝에서 size칸이 모두 있을 때만 평균. 없는 칸은 null로 들어온다 */
function movingAverage(values: (number | null)[], size: number) {
  return values.map((_, index) => {
    const window = values.slice(Math.max(0, index - size + 1), index + 1)
    if (window.length < size || window.includes(null)) return null
    const numbers = window as number[]
    if (size === 13)
      return calculateMA13(numbers.map(close => ({ date: '', close })))[12]
    return round2(numbers.reduce((sum, value) => sum + value, 0) / size)
  })
}

/** 옛 YoY 식. 지금 값과 1년 전 값만 자리에 넣어 부른다 */
function yearOverYear(current: number | null, past: number | null | undefined) {
  if (current === null || past == null) return null
  const slots: (number | null)[] = Array.from({ length: 65 }, () => null)
  slots[12] = past
  slots[64] = current
  return calculateTrendsYoY([], slots)
}

function group(unit: Unit, dates: string[]) {
  const groups = new Map<string, string[]>()
  for (const date of dates) {
    const label = labelOf(unit, date)
    groups.set(label, [...(groups.get(label) ?? []), date])
  }
  return groups
}

/** 이어진 날짜를 구간으로 묶는다. order는 이어짐을 판단할 전체 날짜 */
function toRanges(missing: Set<string>, order: string[]) {
  const ranges: Range[] = []
  let open: Range | null = null
  for (const date of order) {
    if (!missing.has(date)) open = null
    else if (open) open.end = date
    else ranges.push((open = { start: date, end: date }))
  }
  return ranges
}

export function priceMetrics({ trading_days, prices }: PriceInput) {
  const byDate = new Map(prices.map(price => [price.date, price]))
  const last = prices[prices.length - 1].date
  const arrived = trading_days.filter(date => date <= last)
  const missing = new Set(arrived.filter(date => !byDate.has(date)))

  const dayAverages = movingAverage(
    arrived.map(date => byDate.get(date)?.close ?? null),
    7
  )
  const day = arrived.flatMap((date, index) =>
    byDate.has(date) ? [{ date, average: dayAverages[index] }] : []
  )

  const summarize = (unit: Unit) => {
    const slots = [...group(unit, trading_days)]
      .filter(([, dates]) => dates[dates.length - 1] <= last)
      .map(([label, dates]) => {
        const rows = dates.flatMap(date => byDate.get(date) ?? [])
        if (rows.length === 0) return { label, bar: null }
        return {
          label,
          bar: {
            open: rows[0].open,
            high: Math.max(...rows.map(row => row.high)),
            low: Math.min(...rows.map(row => row.low)),
            close: rows[rows.length - 1].close,
            volume: rows.reduce((sum, row) => sum + row.volume, 0),
          },
        }
      })
    const closes = slots.map(slot => slot.bar?.close ?? null)
    const averages = movingAverage(closes, unit === 'week' ? 13 : 3)
    const compared = unit === 'week' ? averages : closes
    const past = new Map(slots.map((slot, i) => [slot.label, compared[i]]))
    return slots.flatMap(({ label, bar }, index) => {
      if (!bar) return []
      const average = averages[index]
      const gap = percentageChange(bar.close, average ?? undefined)
      return [
        {
          date: label,
          ...bar,
          average,
          yoy_percent: yearOverYear(
            compared[index],
            past.get(yearBefore(unit, label))
          ),
          gap_percent: unit === 'week' && gap !== null ? round2(gap) : null,
        },
      ]
    })
  }

  return {
    range: { start: prices[0].date, end: last },
    missing: toRanges(missing, arrived),
    day,
    week: summarize('week'),
    month: summarize('month'),
  }
}

/** 묶은 평균을 가장 높은 기간이 100이 되게 다시 맞추고 지표를 붙인다 */
function interestPoints(
  unit: Unit,
  slots: { label: string; covers: Range; mean: number | null }[]
) {
  const peak = Math.max(0, ...slots.map(slot => slot.mean ?? 0))
  const values = slots.map(({ mean }) =>
    mean === null ? null : peak === 0 ? 0 : round2((mean / peak) * 100)
  )
  const averages = movingAverage(values, unit === 'week' ? 13 : 3)
  const compared = unit === 'week' ? averages : values
  const past = new Map(slots.map((slot, i) => [slot.label, compared[i]]))
  return slots.flatMap(({ label, covers }, index) => {
    const value = values[index]
    if (value === null) return []
    return [
      {
        date: label,
        covers,
        value,
        average: averages[index],
        yoy_percent: yearOverYear(
          compared[index],
          past.get(yearBefore(unit, label))
        ),
      },
    ]
  })
}

/** 앞뒤가 잘린 주와 달은 버리고, 안에서 빠진 날은 남은 날로 평균 낸다 */
function meansOf(unit: Unit, byDate: Map<string, number>, dates: string[]) {
  const first = dates[0]
  const last = dates[dates.length - 1]
  return [...group(unit, dates)].flatMap(([label, days]) => {
    const end = lastDayOf(unit, label)
    if (label < first || end > last) return []
    const values = days.flatMap(date => byDate.get(date) ?? [])
    const mean = values.length
      ? values.reduce((sum, value) => sum + value, 0) / values.length
      : null
    return [{ label, covers: { start: label, end }, mean }]
  })
}

const datesBetween = (start: string, end: string) =>
  Array.from(
    { length: (Date.parse(end) - Date.parse(start)) / DAY + 1 },
    (_, i) => addDays(start, i)
  )

export function naverMetrics({ start, end, values }: NaverInput) {
  const byDate = new Map(values.map(({ date, value }) => [date, value]))
  const dates = datesBetween(start, end)
  const averages = movingAverage(
    dates.map(date => byDate.get(date) ?? null),
    7
  )
  return {
    range: { start, end },
    missing: toRanges(new Set(dates.filter(date => !byDate.has(date))), dates),
    day: dates.flatMap((date, index) =>
      byDate.has(date) ? [{ date, average: averages[index] }] : []
    ),
    week: interestPoints('week', meansOf('week', byDate, dates)),
    month: interestPoints('month', meansOf('month', byDate, dates)),
  }
}

export function googleMetrics({ weeks }: GoogleInput) {
  const done = weeks.filter(week => !week.partial)
  const byDate = new Map(
    done.flatMap(({ start, value }) =>
      datesBetween(start, addDays(start, 6)).map(date => [date, value] as const)
    )
  )
  const start = done[0].start
  const end = addDays(done[done.length - 1].start, 6)
  const dates = datesBetween(start, end)
  const byStart = new Map(done.map(week => [week.start, week.value]))
  const slots = Array.from({ length: dates.length / 7 }, (_, index) => {
    const sunday = addDays(start, index * 7)
    return {
      label: addDays(sunday, 1),
      covers: { start: sunday, end: addDays(sunday, 6) },
      mean: byStart.get(sunday) ?? null,
    }
  })
  return {
    range: { start, end },
    missing: toRanges(new Set(dates.filter(date => !byDate.has(date))), dates),
    week: interestPoints('week', slots),
    month: interestPoints('month', meansOf('month', byDate, dates)),
  }
}
