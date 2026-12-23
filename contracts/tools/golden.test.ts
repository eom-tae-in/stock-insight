// @vitest-environment node
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'

import { calculateWeeklyYoY } from '@/lib/calculations'
import { calculateMA13 } from '@/lib/indicators'
import { goldenCases, serialize } from './golden-cases'
import { googleMetrics, naverMetrics, priceMetrics } from './metrics'

const root = path.resolve(__dirname, '..')
const cases = goldenCases()

function expectedOf<T>(name: string) {
  const found = cases.find(({ path }) => path.endsWith(`/${name}.json`))
  if (!found) throw new Error(`${name} 정답 데이터가 없습니다`)
  return found.content.expected as T
}
type Price = ReturnType<typeof priceMetrics>
type Naver = ReturnType<typeof naverMetrics>
type Google = ReturnType<typeof googleMetrics>
const at = <T extends { date: string }>(rows: T[], date: string) =>
  rows.find(row => row.date === date)

describe('정답 데이터 파일', () => {
  it.each(cases)('$path 은 기준 계산과 같다', ({ path: file, content }) => {
    const target = path.join(root, file)
    if (process.env.UPDATE_GOLDEN) {
      mkdirSync(path.dirname(target), { recursive: true })
      writeFileSync(target, `${serialize(content)}\n`)
    }
    expect(JSON.parse(readFileSync(target, 'utf8'))).toEqual(
      JSON.parse(JSON.stringify(content))
    )
  })
})

describe('옛 구현과 비교', () => {
  it('빈 곳이 없는 구간에서는 13주 평균과 주별 YoY가 옛 결과와 같다', () => {
    const weeks = expectedOf<Price>('long-history').week.filter(
      ({ date }) => date < '2023-10-02'
    )
    expect(weeks.length).toBeGreaterThan(150)
    expect(weeks.map(week => week.average)).toEqual(calculateMA13(weeks))
    expect(weeks.map(week => week.yoy_percent)).toEqual(
      calculateWeeklyYoY(weeks)
    )
  })
})

describe('빈 값과 주 경계', () => {
  it('쉰 주는 만들지 않고, 평균은 이어지며, 1년 뒤 YoY만 null이다', () => {
    const { week, missing } = expectedOf<Price>('long-history')
    expect(missing).toEqual([])
    expect(at(week, '2023-10-02')).toBeUndefined()
    expect(at(week, '2023-10-09')?.average).not.toBeNull()
    expect(at(week, '2024-09-30')?.yoy_percent).toBeNull()
    expect(at(week, '2024-10-07')?.yoy_percent).not.toBeNull()
  })

  it('데이터가 다 들어오지 않은 주와 달은 없다', () => {
    const { week, month } = expectedOf<Price>('long-history')
    expect(week.at(-1)?.date).toBe('2026-12-14')
    expect(month.at(-1)?.date).toBe('2026-11-01')
  })

  it('수집이 빠진 주가 13주 안에 있으면 평균도 YoY도 null이다', () => {
    const { week, missing } = expectedOf<Price>('collection-gap')
    expect(missing).toEqual([
      { start: '2024-06-05', end: '2024-06-05' },
      { start: '2024-09-09', end: '2024-09-13' },
      { start: '2024-11-29', end: '2024-11-29' },
    ])
    expect(at(week, '2024-09-02')?.average).not.toBeNull()
    expect(at(week, '2024-09-16')?.average).toBeNull()
    expect(at(week, '2024-12-02')?.average).toBeNull()
    expect(at(week, '2024-12-09')?.average).not.toBeNull()
    expect(at(week, '2025-12-01')?.yoy_percent).toBeNull()
    expect(at(week, '2025-12-08')?.yoy_percent).not.toBeNull()
  })

  it('13주와 65주가 되기 전에는 null, 변화가 없으면 0이다', () => {
    const { week } = expectedOf<Price>('flat-65-weeks')
    expect(week.map(row => row.average)).toEqual([
      ...Array(12).fill(null),
      ...Array(53).fill(100),
    ])
    expect(week.map(row => row.yoy_percent)).toEqual([
      ...Array(64).fill(null),
      0,
    ])
  })

  it('손으로 계산한 YoY와 같다', () => {
    expect(expectedOf<Price>('step-up').week.at(-1)?.yoy_percent).toBe(100)
    expect(
      expectedOf<Price>('negative-half-rounding').week.at(-1)?.yoy_percent
    ).toBe(-3.12)
  })

  it('실제 값 0은 0으로 두고, 1년 전이 0이면 null이다', () => {
    const { week } = expectedOf<Naver>('naver-zero-base')
    expect(week[0].value).toBe(0)
    expect(week[12].average).toBe(0)
    expect(week[64].yoy_percent).toBeNull()
    expect(week[72].yoy_percent).not.toBeNull()
    const zero = expectedOf<Naver>('naver-all-zero').week
    expect(zero.every(row => row.value === 0)).toBe(true)
    expect(zero.every(row => row.yoy_percent === null)).toBe(true)
  })

  it('네이버는 앞뒤가 잘린 주와 달을 버리고 최고 기간을 100으로 맞춘다', () => {
    const { week, month } = expectedOf<Naver>('naver-five-years')
    expect(week[0].date).toBe('2021-12-27')
    expect(week.at(-1)?.date).toBe('2026-12-14')
    expect(month[0].date).toBe('2022-01-01')
    expect(month.at(-1)?.date).toBe('2026-11-01')
    expect(Math.max(...week.map(row => row.value))).toBe(100)
    expect(Math.max(...month.map(row => row.value))).toBe(100)
  })

  it('Google 주는 다음 날 월요일에 붙고 미완성 주는 빠진다', () => {
    const { week } = expectedOf<Google>('google-five-years')
    expect(week[0]).toMatchObject({
      date: '2021-12-20',
      covers: { start: '2021-12-19', end: '2021-12-25' },
    })
    expect(week).toHaveLength(261)
    const partial = expectedOf<Google>('google-partial-peak')
    expect(Math.max(...partial.week.map(row => row.value))).toBe(100)
    expect(at(partial.week, '2024-08-05')).toBeUndefined()
    expect(partial.missing).toEqual([
      { start: '2024-08-04', end: '2024-08-10' },
    ])
  })
})
