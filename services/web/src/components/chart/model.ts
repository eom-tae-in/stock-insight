import { shortDate } from '@/lib/format'
import type { InterestSeries, PriceSeries } from '@/lib/types'

export type ChartLayout = 'overlay' | 'split' | 'list'
export type LineStyle = 'solid' | 'dashed' | 'dotted'

export type ChartPoint = {
  readonly date: string
  readonly value: number
  readonly average: number | null
  /** 점 하나가 나타내는 기간. 하루면 start와 end가 같다. */
  readonly start: string
  readonly end: string
  /** 분할을 반영하기 전의 실제 종가. 반영한 값과 다를 때만 있다. */
  readonly traded?: number
}

export type ChartLine = {
  readonly key: string
  readonly name: string
  readonly kind: 'price' | 'interest'
  readonly currency: PriceSeries['currency']
  /** globals.css의 색 이름 */
  readonly color: string
  readonly style: LineStyle
  /** Google 관심도는 한 주에 값이 하나라 계단으로 그린다. */
  readonly step: boolean
  readonly daily: boolean
  readonly points: readonly ChartPoint[]
  readonly missing: readonly { readonly start: string; readonly end: string }[]
  readonly splits: readonly { readonly date: string; readonly label: string }[]
}

type Look = Pick<ChartLine, 'color' | 'style'>

const DAY = 86_400_000

function periodEnd(date: string, interval: PriceSeries['interval']): string {
  if (interval === 'day') return date
  const start = new Date(`${date}T00:00:00Z`)
  const end =
    interval === 'week'
      ? new Date(start.getTime() + 6 * DAY)
      : new Date(Date.UTC(start.getUTCFullYear(), start.getUTCMonth() + 1, 0))
  return end.toISOString().slice(0, 10)
}

export function priceLine(series: PriceSeries, look: Look): ChartLine {
  return {
    key: series.series_key,
    name: series.name,
    kind: 'price',
    currency: series.currency,
    ...look,
    step: false,
    daily: series.interval === 'day',
    points: series.points.map(point => ({
      date: point.date,
      value: point.close,
      average: point.average,
      start: point.date,
      end: periodEnd(point.date, series.interval),
      ...(Math.abs(point.traded_close - point.close) >
        Math.abs(point.close) * 0.001 && { traded: point.traded_close }),
    })),
    missing: series.missing,
    splits: series.splits.map(({ date, from, to }) => ({
      date,
      label: to > from ? `${to}:${from} 분할` : `${from}:${to} 병합`,
    })),
  }
}

export function interestLine(
  series: InterestSeries,
  name: string,
  look: Look
): ChartLine {
  return {
    key: series.series_key,
    name,
    kind: 'interest',
    currency: null,
    ...look,
    step: series.provider === 'GOOGLE',
    daily: series.resolution === 'day',
    points: series.points.map(point => ({
      date: point.date,
      value: point.value,
      average: point.average,
      start: point.covers.start,
      end: point.covers.end,
    })),
    missing: series.missing,
    splits: [],
  }
}

export type DateRange = { readonly from: string; readonly to: string }

/** 고른 기간과 하루라도 겹치는 점. 배열은 날짜 순서다. */
export const within = (line: ChartLine, range: DateRange) =>
  line.points.filter(
    point => point.end >= range.from && point.start <= range.to
  )

/** 종목이 둘 이상이면 기간 첫날을 100으로 맞춘다. 단위가 다른 가격을 나란히 보기 위해서다. */
export function rebase(line: ChartLine, range: DateRange): ChartLine {
  const base = within(line, range)[0]?.value
  if (!base) return line
  return {
    ...line,
    points: line.points.map(point => ({
      ...point,
      value: (point.value / base) * 100,
      average: point.average === null ? null : (point.average / base) * 100,
    })),
  }
}

const nextDay = (date: string) =>
  new Date(Date.parse(date) + DAY).toISOString().slice(0, 10)

export type PlotPoint = [date: string, value: number | null]

/**
 * 수집이 빠진 구간에서 선을 끊고, 그 자리를 잇는 점선을 따로 만든다.
 * 휴장일은 missing에 없으므로 선이 그대로 이어진다.
 */
export function splitMissing(
  points: readonly ChartPoint[],
  missing: ChartLine['missing'],
  valueOf: (point: ChartPoint) => number | null = point => point.value
) {
  const solid: PlotPoint[] = []
  const bridges: PlotPoint[][] = []
  points.forEach((point, index) => {
    const previous = points[index - 1]
    const start = previous && nextDay(previous.end)
    if (
      start &&
      start < point.date &&
      missing.some(hole => hole.end >= start && hole.start < point.date)
    ) {
      solid.push([start, null])
      bridges.push([
        [previous.date, valueOf(previous)],
        [point.date, valueOf(point)],
      ])
    }
    solid.push([point.date, valueOf(point)])
  })
  return { solid, bridges }
}

/** 마우스가 있는 날짜의 점. 계단과 주 값은 그 기간 안이면 같은 점이다. */
export function pointAt(line: ChartLine, date: string): ChartPoint | undefined {
  let low = 0
  let high = line.points.length - 1
  while (low <= high) {
    const middle = (low + high) >> 1
    if (line.points[middle].date <= date) low = middle + 1
    else high = middle - 1
  }
  const point = line.points[high]
  if (!point) return undefined
  const last = point.end > point.date ? point.end : point.date
  return date <= last ? point : undefined
}

export function periodLabel(point: ChartPoint): string {
  const start = point.start.replaceAll('-', '.')
  if (point.start === point.end) return start
  return `${start} ~ ${
    point.start.slice(0, 4) === point.end.slice(0, 4)
      ? shortDate(point.end)
      : point.end.replaceAll('-', '.')
  }`
}
