import type { Card, Relation } from './types'

export type RelationView = {
  readonly text: string
  readonly direction: 'SAME' | 'OPPOSITE' | 'NONE' | 'UNKNOWN'
  readonly label: '뚜렷함' | '보통' | null
}

/** 문장을 만드는 데 필요한 것 */
export type RelationSummary = Pick<
  Relation,
  'verdict' | 'direction' | 'lag_weeks'
>

/** 화면 명세 2장의 문장 표. 지난 기간의 기록이라 늘 과거형이다. */
export function describeRelation(relation: RelationSummary): RelationView {
  if (relation.verdict === 'INSUFFICIENT_DATA')
    return {
      text: '아직 판단할 데이터가 부족해요',
      direction: 'UNKNOWN',
      label: null,
    }
  if (relation.verdict === 'NONE' || relation.direction === null)
    return {
      text: '뚜렷한 관계는 안 보였어요',
      direction: 'NONE',
      label: null,
    }
  const lag = relation.lag_weeks ?? 0
  const weeks = Math.abs(lag)
  const same = relation.direction === 'SAME'
  const when = weeks === 0 ? '같은 주에' : `${weeks}주 뒤`
  const text =
    lag < 0
      ? same
        ? `주가가 오르면 ${when} 관심도도 올랐어요`
        : `주가가 내리면 ${when} 관심도가 올랐어요`
      : same
        ? `관심도가 오르면 ${when} 주가도 올랐어요`
        : `관심도가 오르면 ${when} 주가는 내렸어요`
  return {
    text,
    direction: relation.direction,
    label: relation.verdict === 'CLEAR' ? '뚜렷함' : '보통',
  }
}

const VERDICT_ORDER: Readonly<Record<Relation['verdict'], number>> = {
  CLEAR: 0,
  MODERATE: 1,
  NONE: 2,
  INSUFFICIENT_DATA: 3,
}
const PENDING = 4
const SINGLE = 5

/** 관계가 높은 순서. 계산을 기다리는 카드는 단독 카드 바로 앞, 단독 카드는 맨 뒤다. */
export function sortCards(
  cards: readonly Card[],
  relationOf: (card: Card) => Relation | undefined
): Card[] {
  const rank = (card: Card) => {
    if (!card.keyword || !card.stock) return { group: SINGLE, strength: 0 }
    const relation = relationOf(card)
    return relation
      ? {
          group: VERDICT_ORDER[relation.verdict],
          strength: Math.abs(relation.correlation ?? 0),
        }
      : { group: PENDING, strength: 0 }
  }
  return cards
    .map(card => ({ card, ...rank(card) }))
    .sort((a, b) => a.group - b.group || b.strength - a.strength)
    .map(({ card }) => card)
}
