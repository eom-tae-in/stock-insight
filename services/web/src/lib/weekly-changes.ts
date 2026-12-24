import { josa } from './josa'
import { addDays } from './period'
import type { Card, InterestSeries, PriceSeries } from './types'

/** 전년 대비(%). PRD 4.7의 기준 */
export const SURGE = 20
export const SLOWDOWN = -15
const MAX_CHANGES = 3

export type Change = {
  readonly kind: 'DIVERGENCE' | 'SURGE' | 'SLOWDOWN'
  readonly card: Card
  readonly yoy: number
  /** 주가가 13주 평균에서 벗어난 정도(%). DIVERGENCE에만 있다. */
  readonly gap?: number
}

/** 끝난 주 가운데 가장 최근 것의 월요일. 오늘은 한국 날짜다. */
export function lastWeek(today: string): string {
  const weekday = (new Date(`${today}T00:00:00Z`).getUTCDay() + 6) % 7
  return addDays(today, -weekday - 7)
}

/** 마지막 주의 값. 갱신이 두 주 넘게 밀린 것은 "이번 주"의 변화가 아니므로 뺀다. */
export function latest<T extends { readonly date: string }>(
  points: readonly T[] | undefined,
  week: string
): T | undefined {
  const last = points?.at(-1)
  return last && last.date >= addDays(week, -7) ? last : undefined
}

/**
 * 홈의 이번 주 변화. 관심↑주가↓, 관심 급등, 관심 둔화 순서이고 같은 종류에서는 많이 변한 것이 먼저다.
 * 같은 쌍은 한 번만, 급등과 둔화는 키워드마다 한 번만 넣는다.
 */
export function findChanges(
  cards: readonly Card[],
  interestOf: (key: string) => InterestSeries | undefined,
  priceOf: (key: string) => PriceSeries | undefined,
  week: string
): Change[] {
  const divergences = new Map<string, Change>()
  const moves = new Map<string, Change>()
  for (const card of cards) {
    if (!card.keyword) continue
    const keyword = card.keyword.series_key
    const yoy = latest(interestOf(keyword)?.points, week)?.yoy_percent
    if (yoy == null) continue
    const gap =
      card.stock &&
      latest(priceOf(card.stock.series_key)?.points, week)?.gap_percent
    if (card.stock && yoy >= SURGE && gap != null && gap <= -0.05) {
      const pair = `${keyword}\n${card.stock.series_key}`
      if (!divergences.has(pair))
        divergences.set(pair, { kind: 'DIVERGENCE', card, yoy, gap })
    }
    if (yoy < SURGE && yoy > SLOWDOWN) continue
    // 같은 키워드라면 함께 볼 종목이 있는 카드를 보여 준다.
    if (!moves.has(keyword) || (card.stock && !moves.get(keyword)?.card.stock))
      moves.set(keyword, {
        kind: yoy >= SURGE ? 'SURGE' : 'SLOWDOWN',
        card,
        yoy,
      })
  }
  const byAmount = (a: Change, b: Change) => Math.abs(b.yoy) - Math.abs(a.yoy)
  const diverged = new Set(
    [...divergences.values()].map(change => change.card.keyword?.series_key)
  )
  const rest = [...moves.values()]
    .filter(change => !diverged.has(change.card.keyword?.series_key))
    .sort(byAmount)
  return [
    ...[...divergences.values()].sort(byAmount),
    ...rest.filter(change => change.kind === 'SURGE'),
    ...rest.filter(change => change.kind === 'SLOWDOWN'),
  ].slice(0, MAX_CHANGES)
}

export function describeChange({ kind, card, yoy, gap }: Change): string {
  const keyword = card.keyword?.label ?? ''
  const amount = `${Math.abs(yoy).toFixed(1)}%`
  if (kind === 'DIVERGENCE')
    return `${keyword} 관심도는 1년 전보다 ${amount} 높고, ${josa(card.stock?.name ?? '', '은', '는')} 13주 평균보다 ${Math.abs(gap ?? 0).toFixed(1)}% 아래예요`
  return `${keyword} 관심도가 1년 전보다 ${amount} ${kind === 'SURGE' ? '높아요' : '낮아요'}`
}
