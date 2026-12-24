import { describe, expect, it } from 'vitest'
import type { Card, InterestSeries, PriceSeries } from './types'
import { describeChange, findChanges, lastWeek } from './weekly-changes'

const WEEK = '2026-12-14'

const card = (
  keyword: string | null,
  stock: string | null,
  collection: Card['collection'] = 'KEYWORDS'
): Card => ({
  card_id: `${collection} ${keyword} ${stock}`,
  collection,
  created_at: '2026-12-01T00:00:00Z',
  ...(keyword && {
    keyword: { series_key: keyword, label: keyword, provider: 'NAVER' },
  }),
  ...(stock && {
    stock: { series_key: stock, name: stock, ticker: '1', market: 'KOSPI' },
  }),
})

const changes = (
  cards: Card[],
  yoy: Record<string, number | null>,
  gap: Record<string, number | null> = {},
  date = WEEK
) =>
  findChanges(
    cards,
    key =>
      ({
        points: [{ date, yoy_percent: yoy[key] }],
      }) as unknown as InterestSeries,
    key =>
      ({ points: [{ date, gap_percent: gap[key] }] }) as unknown as PriceSeries,
    WEEK
  ).map(change => [
    change.kind,
    change.card.keyword?.label,
    change.card.stock?.name,
  ])

describe('이번 주 변화', () => {
  it('끝난 주의 월요일을 찾는다', () => {
    expect(lastWeek('2026-12-21')).toBe('2026-12-14') // 월요일
    expect(lastWeek('2026-12-27')).toBe('2026-12-14') // 일요일
  })

  it('관심↑주가↓, 급등, 둔화 순서로 세 개까지 고른다', () => {
    expect(
      changes(
        [
          card('둔화', null),
          card('급등', null),
          card('HBM', '하이닉스'),
          card('더급등', null),
        ],
        { 둔화: -15, 급등: 20, 더급등: 90, HBM: 30 },
        { 하이닉스: -4.3 }
      )
    ).toEqual([
      ['DIVERGENCE', 'HBM', '하이닉스'],
      ['SURGE', '더급등', undefined],
      ['SURGE', '급등', undefined],
    ])
  })

  it('기준에 못 미치거나 값이 없으면 변화가 아니다', () => {
    expect(
      changes(
        [
          card('조금', '종목'),
          card('조금 둔화', null),
          card('없음', null),
          card(null, '종목'),
        ],
        { 조금: 19.9, '조금 둔화': -14.9, 없음: null },
        { 종목: -10 }
      )
    ).toEqual([])
  })

  it('두 보관함의 같은 쌍과 같은 키워드는 한 번만 보여 준다', () => {
    expect(
      changes(
        [card('HBM', 'A'), card('HBM', 'A', 'STOCKS'), card('HBM', 'B')],
        { HBM: 50 },
        { A: -1, B: 3 }
      )
    ).toEqual([['DIVERGENCE', 'HBM', 'A']])
    expect(
      changes([card('HBM', null), card('HBM', 'B')], { HBM: 50 }, { B: 3 })
    ).toEqual([['SURGE', 'HBM', 'B']])
  })

  it('오래된 데이터로는 이번 주 변화라고 하지 않는다', () => {
    expect(
      changes([card('급등', null)], { 급등: 50 }, {}, '2026-12-07')
    ).toHaveLength(1)
    expect(
      changes([card('급등', null)], { 급등: 50 }, {}, '2026-11-30')
    ).toEqual([])
  })

  it('화면 문장을 만든다', () => {
    expect(
      describeChange({
        kind: 'DIVERGENCE',
        card: card('HBM', 'SK하이닉스'),
        yoy: 48.2,
        gap: -4.3,
      })
    ).toBe(
      'HBM 관심도는 1년 전보다 48.2% 높고, SK하이닉스는 13주 평균보다 4.3% 아래예요'
    )
    expect(
      describeChange({
        kind: 'SLOWDOWN',
        card: card('보조금', null),
        yoy: -18.3,
      })
    ).toBe('보조금 관심도가 1년 전보다 18.3% 낮아요')
  })
})
