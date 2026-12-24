import { describe, expect, it } from 'vitest'
import type { PriceSeries } from '@/lib/types'
import { canExport, sheetRows } from './export-excel'

const point = (date: string) => ({
  date,
  open: 1,
  high: 2,
  low: 1,
  close: 2,
  volume: 10,
  traded_close: 2,
  average: null,
  yoy_percent: null,
  gap_percent: null,
})
const series = (interval: PriceSeries['interval']) =>
  ({
    series_key: 'KR|005930',
    name: '삼성전자',
    currency: 'KRW',
    interval,
    state: 'READY',
    range: { start: '2026-11-02', end: '2026-12-18' },
    points: [point('2026-11-02'), point('2026-11-09'), point('2026-12-14')],
    missing: [],
    splits: [],
  }) as unknown as PriceSeries

describe('Excel로 저장', () => {
  it('국내 주가만 담을 수 있다', () => {
    expect(canExport('KR|005930')).toBe(true)
    expect(canExport('US|NVDA')).toBe(false)
    expect(canExport('naver|반도체|device=all|gender=all|age=all')).toBe(false)
  })

  it('보이는 기간의 줄만 담고, 하루라도 걸친 주를 넣는다', () => {
    const rows = sheetRows(series('week'), {
      from: '2026-11-11',
      to: '2026-12-31',
    })
    expect(rows.slice(1, -2).map(row => row?.[0])).toEqual([
      '2026-11-09',
      '2026-12-14',
    ])
    expect(JSON.stringify(rows.at(-1))).toContain('12.18까지')
  })

  it('일 단위에는 없는 지표의 칸을 만들지 않는다', () => {
    const range = { from: '2026-11-01', to: '2026-12-31' }
    expect(sheetRows(series('week'), range)[0]).toHaveLength(9)
    expect(sheetRows(series('day'), range)[0]).toHaveLength(7)
  })
})
