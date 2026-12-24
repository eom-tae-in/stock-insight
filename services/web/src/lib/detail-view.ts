import type { ChartLayout, DateRange } from '@/components/chart/model'
import { dateError, PERIODS, rangeError, type Period } from './period'
import type { Card, Collection, Interval } from './types'

/** 기준 하나에 붙일 수 있는 개수 */
export const MAX_ADDED = 3

/** 상세 화면이 주소에 담는 것. 저장하지 않으므로 주소가 유일한 원본이다. */
export type DetailView = {
  readonly base: string
  /** 카드의 상대. 관계 문장은 이 쌍의 것이다. */
  readonly pair?: string
  /** 차트에 붙인 것. 처음에는 카드의 상대 하나다. */
  readonly added: readonly string[]
  /** 고르지 않았으면 이 브라우저에 기억한 보기 방식을 쓴다. */
  readonly layout?: ChartLayout
  readonly period: Period
  readonly interval: Interval
}

const isLayout = (value: string | null): value is ChartLayout =>
  value === 'overlay' || value === 'split' || value === 'list'
const isInterval = (value: string | null): value is Interval =>
  value === 'day' || value === 'week' || value === 'month'

function parsePeriod(params: URLSearchParams): Period {
  const from = params.get('from')
  const to = params.get('to')
  if (from && to && !dateError(from) && !dateError(to) && !rangeError(from, to))
    return { from, to } satisfies DateRange
  const id = params.get('period')
  return PERIODS.find(period => period.id === id)?.id ?? '5y'
}

/** 주소가 틀렸으면 틀린 부분만 기본값으로 바꾼다. 기준이 없으면 null. */
export function parseDetailView(params: URLSearchParams): DetailView | null {
  const base = params.get('key')
  if (!base) return null
  const pair = params.get('pair') || undefined
  const keys = params.has('with') ? params.getAll('with') : [pair ?? '']
  const layout = params.get('view')
  const interval = params.get('unit')
  return {
    base,
    pair: pair === base ? undefined : pair,
    added: [...new Set(keys)]
      .filter(key => key !== '' && key !== base)
      .slice(0, MAX_ADDED),
    layout: isLayout(layout) ? layout : undefined,
    period: parsePeriod(params),
    interval: isInterval(interval) ? interval : 'week',
  }
}

export function detailQuery(view: DetailView): string {
  const params = new URLSearchParams({ key: view.base })
  if (view.pair) params.set('pair', view.pair)
  if (view.added.join('\n') !== (view.pair ?? ''))
    for (const key of view.added.length ? view.added : [''])
      params.append('with', key)
  if (view.layout) params.set('view', view.layout)
  if (typeof view.period === 'object') {
    params.set('from', view.period.from)
    params.set('to', view.period.to)
  } else if (view.period !== '5y') params.set('period', view.period)
  if (view.interval !== 'week') params.set('unit', view.interval)
  return params.toString()
}

const PATHS = {
  STOCKS: '/stocks/detail',
  KEYWORDS: '/keywords/detail',
} as const

/** 관계 높은 키워드나 종목을 찾는 화면 */
export const discoverHref = (collection: Collection, base: string) =>
  `${collection === 'STOCKS' ? '/stocks' : '/keywords'}/discover?${new URLSearchParams({ key: base })}`

export function detailHref(
  collection: Collection,
  base: string,
  pair?: string
): string {
  const params = new URLSearchParams({ key: base, ...(pair && { pair }) })
  return `${PATHS[collection]}?${params}`
}

export function cardHref({ collection, stock, keyword }: Card): string {
  const [base, pair] =
    collection === 'STOCKS' ? [stock, keyword] : [keyword, stock]
  return detailHref(collection, base?.series_key ?? '', pair?.series_key)
}
