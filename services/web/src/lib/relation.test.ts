import { describe, expect, it } from 'vitest'
import { describeRelation, sortCards } from './relation'
import type { Card, Relation } from './types'

const relation = (over: Partial<Relation>): Relation => ({
  verdict: 'CLEAR',
  direction: 'SAME',
  lag_weeks: 0,
  correlation: 0.5,
  period: {
    from: '2025-12-01',
    to: '2026-12-01',
  } as unknown as Relation['period'],
  calculated_at: '2026-12-01T00:00:00Z',
  ...over,
})

describe('관계 문장', () => {
  it.each([
    ['SAME', 2, '관심도가 오르면 2주 뒤 주가도 올랐어요'],
    ['SAME', 0, '관심도가 오르면 같은 주에 주가도 올랐어요'],
    ['SAME', -3, '주가가 오르면 3주 뒤 관심도도 올랐어요'],
    ['OPPOSITE', 1, '관심도가 오르면 1주 뒤 주가는 내렸어요'],
    ['OPPOSITE', 0, '관심도가 오르면 같은 주에 주가는 내렸어요'],
    ['OPPOSITE', -1, '주가가 내리면 1주 뒤 관심도가 올랐어요'],
  ] as const)('%s %i주', (direction, lag_weeks, text) => {
    expect(describeRelation(relation({ direction, lag_weeks }))).toEqual({
      text,
      direction,
      label: '뚜렷함',
    })
  })

  it('기준에 못 미치면 라벨을 붙이지 않는다', () => {
    expect(
      describeRelation(relation({ verdict: 'NONE', direction: null }))
    ).toMatchObject({ text: '뚜렷한 관계는 안 보였어요', label: null })
    expect(
      describeRelation(
        relation({ verdict: 'INSUFFICIENT_DATA', direction: null })
      )
    ).toMatchObject({ text: '아직 판단할 데이터가 부족해요', label: null })
  })
})

it('카드는 라벨, 상관의 크기, 계산 대기, 단독 순서로 놓인다', () => {
  const card = (card_id: string, pair = true): Card => ({
    card_id,
    collection: 'STOCKS',
    created_at: '',
    stock: { series_key: 'KR|1', name: 'a', ticker: '1', market: 'KOSPI' },
    ...(pair && {
      keyword: { series_key: 'naver|a', label: 'a', provider: 'NAVER' },
    }),
  })
  const relations: Record<string, Relation> = {
    weak: relation({ correlation: 0.41 }),
    strong: relation({ correlation: -0.8 }),
    moderate: relation({ verdict: 'MODERATE', correlation: 0.39 }),
    none: relation({ verdict: 'NONE', correlation: 0.1 }),
    short: relation({ verdict: 'INSUFFICIENT_DATA', correlation: null }),
  }
  const cards = [
    card('single', false),
    ...['pending', 'short', 'none', 'moderate', 'weak', 'strong'].map(id =>
      card(id)
    ),
  ]
  expect(
    sortCards(cards, ({ card_id }) => relations[card_id]).map(c => c.card_id)
  ).toEqual([
    'strong',
    'weak',
    'moderate',
    'none',
    'short',
    'pending',
    'single',
  ])
})
