import type { ChartLine, ChartPoint } from '@/components/chart/model'
import { addDays, today } from '@/lib/period'
import type { RelationSummary } from '@/lib/relation'
import { lastWeek } from '@/lib/weekly-changes'

// 소개와 예시에만 쓰는 지어낸 값이다. 실제 주가와 검색량이 아니다.

const WEEKS = 260

/** 볼 때마다 같은 모양이 나오도록 정해진 식으로 만든다. */
function wave(index: number, seed: number): number {
  const noise = Math.sin(index * 12.9898 + seed * 78.233) * 43758.5453
  return (
    Math.sin(index / (17 + seed) + seed) * 0.5 +
    Math.sin(index / (41 + seed * 3) + seed * 2) * 0.35 +
    Math.sin(index / 5 + seed) * 0.1 +
    (noise - Math.floor(noise) - 0.5) * 0.12
  )
}

function points(valueOf: (index: number) => number): ChartPoint[] {
  const first = addDays(lastWeek(today()), -7 * (WEEKS - 1))
  return Array.from({ length: WEEKS }, (_, index) => {
    const date = addDays(first, index * 7)
    return {
      date,
      value: valueOf(index),
      average: null,
      start: date,
      end: addDays(date, 6),
    }
  })
}

function interest(seed: number) {
  const values = Array.from({ length: WEEKS }, (_, index) => wave(index, seed))
  const min = Math.min(...values)
  const range = Math.max(...values) - min
  return points(index => Math.round(10 + ((values[index] - min) / range) * 90))
}

/** 관심도보다 2주 늦게 움직이게 만들었다. */
const price = () =>
  points(
    index =>
      Math.round((68_000 + index * 60 + wave(index - 2, 1) * 14_000) / 100) *
      100
  )

const BASE = {
  currency: null,
  style: 'solid',
  step: false,
  daily: false,
  missing: [],
  splits: [],
} as const

const KEYWORDS = [
  { name: '반도체', color: 'interest', seed: 1 },
  { name: 'HBM', color: 'keyword-2', seed: 4 },
  { name: '공매도', color: 'keyword-3', seed: 7 },
] as const

export const exampleLines = (): readonly ChartLine[] => [
  {
    ...BASE,
    key: 'price',
    name: '삼성전자',
    kind: 'price',
    currency: 'KRW',
    color: 'price',
    points: price(),
  },
  ...KEYWORDS.map(({ name, color, seed }) => ({
    ...BASE,
    key: name,
    name,
    kind: 'interest' as const,
    color,
    points: interest(seed),
  })),
]

export const EXAMPLE_RELATION: RelationSummary = {
  verdict: 'CLEAR',
  direction: 'SAME',
  lag_weeks: 2,
}
