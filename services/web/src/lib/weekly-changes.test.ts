import { readFileSync } from 'node:fs'
import path from 'node:path'
import { describe, expect, it } from 'vitest'
import type { Card, InterestSeries, PriceSeries } from './types'
import { describeChange, findChanges, lastWeek } from './weekly-changes'

type Values = Record<string, [week: string, value: number | null]>

/** 주간 요약 메일(analysis)과 같은 정답 데이터. 한쪽만 바꾸면 다른 쪽의 검사가 실패한다. */
const golden = JSON.parse(
  readFileSync(
    path.resolve('../../contracts/analysis/testdata/weekly-changes.json'),
    'utf8'
  )
) as {
  week: string
  cases: {
    name: string
    cards: [keyword: string | null, stock: string | null][]
    yoy: Values
    gap: Values
    expected: [string, string, string | null, string][]
  }[]
}

const card = (keyword: string | null, stock: string | null): Card => ({
  card_id: `${keyword} ${stock}`,
  collection: 'KEYWORDS',
  created_at: '2026-12-01T00:00:00Z',
  ...(keyword && {
    keyword: { series_key: keyword, label: keyword, provider: 'NAVER' },
  }),
  ...(stock && {
    stock: { series_key: stock, name: stock, ticker: '1', market: 'KOSPI' },
  }),
})

const series = (values: Values, field: string) => (key: string) => ({
  points: values[key]
    ? [{ date: values[key][0], [field]: values[key][1] }]
    : [],
})

describe('이번 주 변화', () => {
  it('끝난 주의 월요일을 찾는다', () => {
    expect(lastWeek('2026-12-21')).toBe('2026-12-14') // 월요일
    expect(lastWeek('2026-12-27')).toBe('2026-12-14') // 일요일
  })

  it.each(golden.cases)('$name', ({ cards, yoy, gap, expected }) => {
    const changes = findChanges(
      cards.map(([keyword, stock]) => card(keyword, stock)),
      series(yoy, 'yoy_percent') as unknown as (key: string) => InterestSeries,
      series(gap, 'gap_percent') as unknown as (key: string) => PriceSeries,
      golden.week
    )
    expect(
      changes.map(change => [
        change.kind,
        change.card.keyword?.label,
        change.card.stock?.name ?? null,
        describeChange(change),
      ])
    ).toEqual(expected)
  })
})
