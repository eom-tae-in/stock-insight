'use client'
import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
  type UseQueryOptions,
} from '@tanstack/react-query'
import type {
  Account,
  Card,
  CardPage,
  Collection,
  CollectionState,
  DailyQuota,
  Discovery,
  DiscoveryResults,
  DiscoveryTarget,
  Evidence,
  EvidenceDefault,
  InterestConditions,
  InterestKey,
  InterestSeries,
  Interval,
  NewCard,
  Pair,
  Popular,
  PriceSeries,
  Provider,
  Relation,
  Stock,
  Usage,
} from '@/lib/types'
import { isInterestKey } from '@/lib/series'
import { api, ApiError, queryString } from './client'
import { batchLoader } from './batch'

const MINUTE = 60_000
/** 하루 한 번 갱신되는 데이터라 화면을 옮겨 다닐 때마다 다시 받지 않는다. */
const SERIES_STALE = 10 * MINUTE
const PAIRS_PER_LOOKUP = 200

export type AnySeries = PriceSeries | InterestSeries

export const isCollecting = (state: CollectionState) =>
  state === 'NOT_COLLECTED' || state === 'QUEUED' || state === 'COLLECTING'

const pairId = (pair: Pair) =>
  `${pair.interest_series_key}\n${pair.stock_series_key}`

async function allCards(collection: Collection, signal: AbortSignal) {
  const cards: Card[] = []
  let cursor: string | undefined
  do {
    const page: CardPage = await api(
      `/cards${queryString({ collection, cursor, limit: 500 })}`,
      { signal }
    )
    cards.push(...page.items)
    cursor = page.next_cursor ?? undefined
  } while (cursor)
  return cards
}

export function useCards(collection: Collection) {
  return useQuery({
    queryKey: ['cards', collection],
    queryFn: ({ signal }) => allCards(collection, signal),
    staleTime: MINUTE,
  })
}

export function useAccount() {
  return useQuery({
    queryKey: ['account'],
    queryFn: ({ signal }) => api<Account>('/account', { signal }),
    staleTime: Infinity,
  })
}

export function useUsage() {
  return useQuery({
    queryKey: ['usage'],
    queryFn: ({ signal }) => api<Usage>('/usage', { signal }),
    staleTime: MINUTE,
  })
}

function seriesLoader<T extends AnySeries>(path: string, interval: Interval) {
  return batchLoader<T>(
    async keys =>
      (
        await api<{ series: T[] }>(
          `/${path}${queryString({ keys: [...keys], interval })}`
        )
      ).series,
    series => series.series_key
  )
}

const loaders = {
  price: {
    day: seriesLoader<PriceSeries>('price-series', 'day'),
    week: seriesLoader<PriceSeries>('price-series', 'week'),
    month: seriesLoader<PriceSeries>('price-series', 'month'),
  },
  interest: {
    day: seriesLoader<InterestSeries>('interest-series', 'day'),
    week: seriesLoader<InterestSeries>('interest-series', 'week'),
    month: seriesLoader<InterestSeries>('interest-series', 'month'),
  },
} as const

/** 모으는 중이면 끝날 때까지 다시 본다. 보통 1분 안에 끝나므로 그 뒤로는 천천히 본다. */
function pollInterval(query: {
  readonly state: {
    readonly data?: AnySeries
    readonly dataUpdateCount: number
  }
}): number | false {
  const { data, dataUpdateCount } = query.state
  if (!data || !isCollecting(data.state)) return false
  return dataUpdateCount < 20 ? 3_000 : 15_000
}

function seriesOptions(key: string, interval: Interval, enabled: boolean) {
  return {
    queryKey: ['series', key, interval],
    queryFn: () =>
      isInterestKey(key)
        ? loaders.interest[interval](key)
        : loaders.price[interval](key),
    staleTime: SERIES_STALE,
    refetchInterval: pollInterval,
    enabled,
  } satisfies UseQueryOptions<AnySeries>
}

export function useSeriesList(keys: readonly string[], interval: Interval) {
  return useQueries({
    queries: keys.map(key => seriesOptions(key, interval, true)),
  })
}

const combineSeries = (
  results: readonly {
    readonly data?: AnySeries
    readonly error: Error | null
  }[]
) => ({
  data: results.map(result => result.data),
  errors: results.map(result => result.error),
})

/** 여러 시계열. 내용이 그대로면 `data`도 같은 배열이라 차트를 다시 그리지 않는다. */
export function useSeriesSet(keys: readonly string[], interval: Interval) {
  const client = useQueryClient()
  const result = useQueries({
    queries: keys.map(key => seriesOptions(key, interval, true)),
    combine: combineSeries,
  })
  return {
    ...result,
    refetch: () =>
      client.refetchQueries({ queryKey: ['series'], type: 'active' }),
  }
}

export function usePriceSeries(
  key: string | undefined,
  interval: Interval = 'week',
  enabled = true
) {
  return useQuery({
    ...seriesOptions(key ?? '', interval, enabled && key !== undefined),
    select: data => data as PriceSeries,
  })
}

export function useInterestSeries(
  key: string | undefined,
  interval: Interval = 'week',
  enabled = true
) {
  return useQuery({
    ...seriesOptions(key ?? '', interval, enabled && key !== undefined),
    select: data => data as InterestSeries,
  })
}

type LookupItem = {
  readonly pair: Pair
  readonly state: 'PENDING' | 'READY'
  readonly relation?: Relation
}

async function lookupRelations(pairs: readonly Pair[], signal: AbortSignal) {
  const chunks: Pair[][] = []
  for (let i = 0; i < pairs.length; i += PAIRS_PER_LOOKUP)
    chunks.push(pairs.slice(i, i + PAIRS_PER_LOOKUP))
  const pages = await Promise.all(
    chunks.map(chunk =>
      api<{ items: LookupItem[] }>('/relations/lookup', {
        method: 'POST',
        body: { pairs: chunk },
        signal,
      })
    )
  )
  return pages.flatMap(page => page.items)
}

/** 계산은 보통 1~2초면 끝난다. 처음에는 자주 묻고 갈수록 드물게 묻는다. */
const pendingInterval = (asked: number) =>
  asked < 4 ? 1_500 : asked < 20 ? 5_000 : 30_000

export function cardPair(card: Card): Pair | null {
  return card.keyword && card.stock
    ? {
        interest_series_key: card.keyword.series_key,
        stock_series_key: card.stock.series_key,
      }
    : null
}

/** 카드의 관계. 아직 계산하지 않은 쌍은 결과에 없다. */
export function useRelations(cards: readonly Card[] | undefined) {
  const pairs = [
    ...new Map(
      (cards ?? [])
        .map(cardPair)
        .filter(pair => pair !== null)
        .map(pair => [pairId(pair), pair])
    ).values(),
  ]
  const query = useQuery({
    queryKey: ['relations', pairs.map(pairId).sort()],
    queryFn: ({ signal }) => lookupRelations(pairs, signal),
    enabled: pairs.length > 0,
    staleTime: SERIES_STALE,
    placeholderData: previous => previous,
    refetchInterval: ({ state }) =>
      state.data?.some(item => item.state === 'PENDING')
        ? pendingInterval(state.dataUpdateCount)
        : false,
  })
  const relations = new Map(
    (query.data ?? []).map(item => [pairId(item.pair), item.relation])
  )
  return {
    ...query,
    relationOf: (card: Card): Relation | undefined => {
      const pair = cardPair(card)
      return pair ? relations.get(pairId(pair)) : undefined
    },
  }
}

/** 한 쌍의 관계. 카드로 저장하지 않은 쌍도 볼 수 있다. */
export function usePairRelation(pair: Pair | null) {
  return useQuery({
    queryKey: ['relation', pair && pairId(pair)],
    queryFn: async ({ signal }) => {
      const [item] = pair ? await lookupRelations([pair], signal) : []
      return item?.relation ?? null
    },
    enabled: pair !== null,
    staleTime: SERIES_STALE,
    refetchInterval: ({ state }) =>
      state.data === null ? pendingInterval(state.dataUpdateCount) : false,
  })
}

export type EvidenceConditions = {
  readonly from?: string
  readonly to?: string
  readonly return_basis: Evidence['return_basis']
}

export function useEvidence(pair: Pair, conditions: EvidenceConditions) {
  return useQuery({
    queryKey: ['evidence', pairId(pair), conditions],
    queryFn: ({ signal }) =>
      api<Evidence>(
        `/relations/evidence${queryString({ ...pair, ...conditions })}`,
        { signal }
      ),
    staleTime: SERIES_STALE,
    placeholderData: previous => previous,
    retry: (count, error) =>
      count < 2 && !(error instanceof ApiError && error.status < 500),
  })
}

/** 근거 보기를 처음 열 때의 조건. 정한 적이 없으면 null이다. */
export function useEvidenceDefault() {
  return useQuery({
    queryKey: ['evidence-default'],
    queryFn: async ({ signal }) =>
      (
        await api<{ evidence_default?: EvidenceDefault }>('/evidence-default', {
          signal,
        })
      ).evidence_default ?? null,
    staleTime: Infinity,
  })
}

/** null이면 정한 것을 지운다. */
export function useSetEvidenceDefault() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (value: EvidenceDefault | null) =>
      value
        ? api<void>('/evidence-default', { method: 'PUT', body: value })
        : api<void>('/evidence-default', { method: 'DELETE' }),
    onSuccess: (_, value) => client.setQueryData(['evidence-default'], value),
  })
}

export function usePopular() {
  return useQuery({
    queryKey: ['popular'],
    queryFn: ({ signal }) => api<Popular>('/popular', { signal }),
    staleTime: SERIES_STALE,
  })
}

/** 차트를 열었다고 알린다. 실패해도 화면에는 영향이 없다. */
export function recordViews(series_keys: readonly string[]) {
  api('/series-views', { method: 'POST', body: { series_keys } }).catch(
    () => undefined
  )
}

export function useStockSearch(q: string, limit = 10) {
  return useQuery({
    queryKey: ['stocks', q, limit],
    queryFn: ({ signal }) =>
      api<{ items: Stock[] }>(`/stocks${queryString({ q, limit })}`, {
        signal,
      }).then(result => result.items),
    enabled: q.length > 0,
    staleTime: 10 * MINUTE,
  })
}

export type KeywordRequest = {
  readonly provider: Provider
  readonly keyword: string
} & InterestConditions

export function resolveKeyword(request: KeywordRequest, signal?: AbortSignal) {
  return api<InterestKey>(`/interest-keys${queryString(request)}`, { signal })
}

export function useInterestKey(request: KeywordRequest | null) {
  return useQuery({
    queryKey: ['interest-key', request],
    queryFn: ({ signal }) => {
      if (!request) throw new Error('키워드가 없다')
      return resolveKeyword(request, signal)
    },
    enabled: request !== null,
    staleTime: Infinity,
  })
}

export function requestCollection(
  series_key: string,
  purpose: 'SAVE' | 'COMPARE'
) {
  return api<{ charged: boolean; quota: DailyQuota }>('/collection-requests', {
    method: 'POST',
    body: { series_key, purpose },
  })
}

export function useCollect(purpose: 'SAVE' | 'COMPARE') {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (key: string) => requestCollection(key, purpose),
    onSuccess: (_, key) =>
      Promise.all([
        client.invalidateQueries({ queryKey: ['series', key] }),
        client.invalidateQueries({ queryKey: ['usage'] }),
      ]),
  })
}

/**
 * 한 대상의 찾기. 진행 중이거나 30일 안에 끝난 것이 없으면 null이다.
 * 목록에는 실패한 것이 나오지 않으므로, 여기서 본 찾기는 끝날 때까지 번호로 다시 본다.
 */
export function useDiscovery(base: string, target: DiscoveryTarget) {
  const client = useQueryClient()
  const queryKey = ['discovery', base, target]
  return useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      const known = client.getQueryData<Discovery | null>(queryKey)
      if (known && known.state !== 'SUCCEEDED' && known.state !== 'FAILED')
        return api<Discovery>(`/discoveries/${known.discovery_id}`, { signal })
      const { items } = await api<{ items: Discovery[] }>(
        `/discoveries${queryString({ base_series_key: base, target })}`,
        { signal }
      )
      return items[0] ?? null
    },
    staleTime: MINUTE,
    refetchInterval: ({ state }) =>
      state.data?.state === 'RUNNING'
        ? 2_000
        : state.data?.state === 'WAITING_QUOTA'
          ? MINUTE
          : false,
  })
}

export function useStartDiscovery(base: string, target: DiscoveryTarget) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: async () => {
      const { discovery_id } = await api<{ discovery_id: string }>(
        '/discovery-requests',
        { method: 'POST', body: { base_series_key: base, target } }
      )
      return api<Discovery>(`/discoveries/${discovery_id}`)
    },
    onSuccess: discovery =>
      client.setQueryData(['discovery', base, target], discovery),
    onSettled: () => client.invalidateQueries({ queryKey: ['usage'] }),
  })
}

export type DiscoveryFilters = {
  readonly markets?: readonly string[]
  readonly product_types?: readonly string[]
  readonly min_average_trading_value?: number
  readonly min_market_cap?: number
  readonly include_leveraged?: boolean
}

export function useDiscoveryResults(id: string, filters: DiscoveryFilters) {
  return useInfiniteQuery({
    queryKey: ['discovery-results', id, filters],
    queryFn: ({ pageParam, signal }) =>
      api<DiscoveryResults>(
        `/discoveries/${id}/results${queryString({ ...filters, cursor: pageParam })}`,
        { signal }
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: page => page.next_cursor ?? undefined,
    placeholderData: keepPreviousData,
    staleTime: SERIES_STALE,
  })
}

function useCardMutation<Input, Result>(
  mutationFn: (input: Input) => Promise<Result>
) {
  const client = useQueryClient()
  return useMutation({
    mutationFn,
    onSuccess: () =>
      Promise.all([
        client.invalidateQueries({ queryKey: ['cards'] }),
        client.invalidateQueries({ queryKey: ['usage'] }),
        // 저장하면 아직 없던 시계열의 수집이 시작된다.
        client.invalidateQueries({
          queryKey: ['series'],
          predicate: query => {
            const data = query.state.data as AnySeries | undefined
            return data !== undefined && isCollecting(data.state)
          },
        }),
      ]),
  })
}

export const useCreateCard = () =>
  useCardMutation((body: NewCard) =>
    api<Card>('/cards', { method: 'POST', body })
  )

export const useDeleteCard = () =>
  useCardMutation((id: string) =>
    api<void>(`/cards/${id}`, { method: 'DELETE' })
  )

export const useAttachCounterpart = () =>
  useCardMutation(
    ({
      cardId,
      ...body
    }: {
      cardId: string
      counterpart_series_key: string
      keyword_label?: string
    }) => api<Card>(`/cards/${cardId}`, { method: 'PATCH', body })
  )
