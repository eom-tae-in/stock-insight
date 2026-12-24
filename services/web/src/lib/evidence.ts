import type { Evidence } from './types'

export const CONFIDENCE_NAMES = {
  HIGH: '높음',
  MODERATE: '보통',
  LOW: '낮음',
} as const satisfies Record<Evidence['confidence'], string>

export function describeLag(weeks: number | null): string | null {
  if (weeks === null) return null
  if (weeks === 0) return '같은 주'
  return weeks > 0 ? `관심도가 ${weeks}주 먼저` : `주가가 ${-weeks}주 먼저`
}

/** 받은 판정이 넘은 기준. 넘지 못했으면 가장 낮은 기준을 보여 준다. */
export function describeCriteria({
  relation,
  criteria,
}: Pick<Evidence, 'relation' | 'criteria'>): string {
  return relation.verdict === 'CLEAR'
    ? `상관 ${criteria.clear_correlation} 이상 · 신뢰도 높음`
    : `상관 ${criteria.moderate_correlation} 이상 · 신뢰도 보통 이상`
}

type Phase = Evidence['cycle']['interest_phase']

export function describePhases(interest: Phase, price: Phase): string | null {
  if (interest === null || price === null) return null
  if (interest === price)
    return interest === 'UP' ? '둘 다 오르는 중' : '둘 다 내리는 중'
  return interest === 'UP' ? '관심도만 오르는 중' : '주가만 오르는 중'
}
