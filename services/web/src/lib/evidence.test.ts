import { describe, expect, it } from 'vitest'
import { describeCriteria, describeLag, describePhases } from './evidence'
import type { Evidence } from './types'

const criteria = {
  clear_correlation: 0.4,
  moderate_correlation: 0.2,
} as Evidence['criteria']
const relation = (verdict: string) =>
  ({ verdict }) as unknown as Evidence['relation']

describe('근거 보기의 말', () => {
  it('시차는 어느 쪽이 먼저인지로 읽는다', () => {
    expect(describeLag(2)).toBe('관심도가 2주 먼저')
    expect(describeLag(-1)).toBe('주가가 1주 먼저')
    expect(describeLag(0)).toBe('같은 주')
    expect(describeLag(null)).toBeNull()
  })

  it('넘은 기준을 보여 준다', () => {
    expect(describeCriteria({ relation: relation('CLEAR'), criteria })).toBe(
      '상관 0.4 이상 · 신뢰도 높음'
    )
    expect(describeCriteria({ relation: relation('NONE'), criteria })).toBe(
      '상관 0.2 이상 · 신뢰도 보통 이상'
    )
  })

  it('한쪽이라도 모르면 지금의 방향을 말하지 않는다', () => {
    expect(describePhases('UP', 'UP')).toBe('둘 다 오르는 중')
    expect(describePhases('DOWN', 'UP')).toBe('주가만 오르는 중')
    expect(describePhases(null, 'UP')).toBeNull()
  })
})
