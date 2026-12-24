import { describe, expect, it } from 'vitest'
import {
  pointAt,
  priceLine,
  rebase,
  splitMissing,
  type ChartLine,
  type ChartPoint,
} from './model'
import { comparable, panels, showsAverage } from './option'

const point = (date: string, value: number, end = date): ChartPoint => ({
  date,
  value,
  average: null,
  start: date,
  end,
})
const line = (over: Partial<ChartLine> = {}): ChartLine => ({
  key: 'k',
  name: '이름',
  kind: 'price',
  currency: 'KRW',
  color: 'price',
  style: 'solid',
  step: false,
  daily: true,
  points: [],
  missing: [],
  splits: [],
  ...over,
})

describe('빠진 날', () => {
  it('휴장일은 잇고, 수집이 빠진 날만 끊는다', () => {
    const points = [
      point('2026-12-18', 1), // 금
      point('2026-12-21', 2), // 월
      point('2026-12-24', 3),
    ]
    const { solid, bridges } = splitMissing(points, [
      { start: '2026-12-22', end: '2026-12-23' },
    ])
    expect(solid).toEqual([
      ['2026-12-18', 1],
      ['2026-12-21', 2],
      ['2026-12-22', null],
      ['2026-12-24', 3],
    ])
    expect(bridges).toEqual([
      [
        ['2026-12-21', 2],
        ['2026-12-24', 3],
      ],
    ])
  })

  it('주 보기에서 그 주의 값이 있으면 하루가 빠져도 끊지 않는다', () => {
    const points = [
      point('2026-12-07', 1, '2026-12-13'),
      point('2026-12-14', 2, '2026-12-20'),
    ]
    expect(
      splitMissing(points, [{ start: '2026-12-11', end: '2026-12-15' }]).bridges
    ).toEqual([])
  })
})

it('마우스가 있는 날짜의 값은 그 기간 안에서만 있다', () => {
  const weekly = line({ points: [point('2026-12-07', 1, '2026-12-13')] })
  expect(pointAt(weekly, '2026-12-10')?.value).toBe(1)
  expect(pointAt(weekly, '2026-12-14')).toBeUndefined()
  expect(pointAt(weekly, '2026-12-06')).toBeUndefined()
})

describe('여러 종목', () => {
  const range = { from: '2026-01-02', to: '2026-12-31' }
  const a = line({
    key: 'a',
    points: [
      point('2026-01-01', 10),
      point('2026-01-02', 50),
      point('2026-01-05', 75),
    ],
  })

  it('기간 첫날을 100으로 맞춘다', () => {
    expect(rebase(a, range).points.map(p => p.value)).toEqual([20, 100, 150])
  })

  it('종목이 하나면 실제 가격, 둘이면 맞춘 값이다', () => {
    const interest = line({ kind: 'interest', points: a.points })
    expect(comparable([a, interest], range)[0]).toBe(a)
    const [first, second, third] = comparable([a, a, interest], range)
    expect(first.points[1].value).toBe(100)
    expect(second.points[1].value).toBe(100)
    expect(third).toBe(interest)
  })

  it('나눠 보기는 기준을 위 칸에 둔다', () => {
    expect(panels([a, a, a], 'split').map(p => p.lines.length)).toEqual([1, 2])
    expect(panels([a], 'split')).toHaveLength(1)
    expect(panels([a, a, a], 'list')).toHaveLength(3)
  })
})

it('일 보기에서 긴 기간만 평균을 진하게 그린다', () => {
  const daily = line({ points: [{ ...point('2026-01-01', 1), average: 1 }] })
  expect(showsAverage(daily, { from: '2021-12-24', to: '2026-12-24' })).toBe(
    true
  )
  expect(showsAverage(daily, { from: '2026-06-24', to: '2026-12-24' })).toBe(
    false
  )
})

it('분할은 비율로, 그 전 값에는 실제 거래가를 남긴다', () => {
  const result = priceLine(
    {
      series_key: 'KR|1',
      name: '이름',
      currency: 'KRW',
      interval: 'week',
      state: 'READY',
      updated_at: null,
      range: { start: null, end: null },
      points: [
        {
          date: '2026-12-07',
          open: 1,
          high: 1,
          low: 1,
          close: 100,
          volume: 1,
          traded_close: 1000,
          average: null,
          yoy_percent: null,
          gap_percent: null,
        },
      ],
      missing: [],
      splits: [
        { date: '2026-12-14', from: 1, to: 10 },
        { date: '2026-12-21', from: 5, to: 1 },
      ],
    },
    { color: 'price', style: 'solid' }
  )
  expect(result.points[0]).toMatchObject({ traded: 1000, end: '2026-12-13' })
  expect(result.splits.map(split => split.label)).toEqual([
    '10:1 분할',
    '5:1 병합',
  ])
})
