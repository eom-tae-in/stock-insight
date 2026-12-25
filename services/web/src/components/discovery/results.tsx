'use client'
import { useEffect, useMemo, useRef, useState } from 'react'
import dynamic from 'next/dynamic'
import { Check, Plus, SearchX } from 'lucide-react'
import { toast } from 'sonner'
import { useOpenSearch } from '@/components/card/collection-page'
import { SaveLimitDialog } from '@/components/card/limit-dialogs'
import { RelationSentence } from '@/components/card/relation-sentence'
import {
  interestLine,
  priceLine,
  type ChartLine,
} from '@/components/chart/model'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/lib/api/client'
import {
  recordViews,
  useAttachCounterpart,
  useCards,
  useCreateCard,
  useDeleteCard,
  useDiscoveryResults,
  useSeriesSet,
} from '@/lib/api/queries'
import { periodRange, type Period } from '@/lib/period'
import { sourceText } from '@/lib/source'
import type { Discovery, DiscoveryItem } from '@/lib/types'
import { useChartMode, type ChartMode } from '@/lib/use-chart-mode'
import { useMedia } from '@/lib/use-media'
import { cn } from '@/lib/utils'
import { defaultChoices, Filters, toFilters } from './filters'

const SeriesChart = dynamic(
  () =>
    import('@/components/chart/series-chart').then(
      module => module.SeriesChart
    ),
  { ssr: false, loading: () => <Skeleton className="h-[364px]" /> }
)

export function Results({
  discovery,
  name,
}: {
  readonly discovery: Discovery
  /** 기준의 이름 */
  readonly name: string
}) {
  const { target } = discovery
  const country = target === 'US_STOCK' ? 'US' : 'KR'
  const openSearch = useOpenSearch()
  const [choices, setChoices] = useState(defaultChoices(country))
  const results = useDiscoveryResults(
    discovery.discovery_id,
    target === 'KEYWORD' ? {} : toFilters(choices)
  )
  const [chosen, setChosen] = useState<string>()
  const chart = useRef<HTMLDivElement>(null)
  const narrow = useMedia('(max-width: 1023px)')

  if (discovery.passed_count === 0)
    return (
      <section className="bg-card rounded-lg border">
        <Message
          icon={SearchX}
          title={`뚜렷한 관계를 보인 ${target === 'KEYWORD' ? '키워드를' : '종목을'} 찾지 못했어요`}
          description={`${
            target === 'KR_STOCK'
              ? '국내 종목을'
              : `후보 ${discovery.candidate_count}개를`
          } 모두 확인했어요. 궁금한 ${target === 'KEYWORD' ? '키워드가' : '종목이'} 있으면 직접 검색해 보세요.`}
          action={<Button onClick={openSearch}>키워드나 종목 검색하기</Button>}
        />
      </section>
    )

  const items = results.data?.pages.flatMap(page => page.items) ?? []
  const total = results.data?.pages[0].total ?? 0
  const selected = items.find(item => item.series_key === chosen) ?? items[0]
  const rest = total - items.length
  return (
    <div className="flex flex-col gap-4">
      {target !== 'KEYWORD' && (
        <Filters country={country} value={choices} onChange={setChoices} />
      )}
      {results.data && (
        <p role="status" className="text-text-secondary text-[13px]">
          {target === 'KR_STOCK' ? '국내 종목' : '후보'}{' '}
          {discovery.candidate_count.toLocaleString('ko-KR')}개 중{' '}
          {total.toLocaleString('ko-KR')}개
        </p>
      )}
      {results.isError && !results.data ? (
        <section className="bg-card rounded-lg border">
          <LoadError
            error={results.error}
            title="결과를 불러오지 못했어요"
            description="찾은 결과는 그대로 있어요. 잠시 뒤 다시 시도해 주세요."
            onRetry={() => void results.refetch()}
          />
        </section>
      ) : !results.data ? (
        <Skeleton className="h-[480px] rounded-lg" />
      ) : !selected ? (
        <section className="bg-card rounded-lg border">
          <Message
            icon={SearchX}
            title="조건에 맞는 종목이 없어요"
            description="조건을 넓히면 더 볼 수 있어요"
            action={
              <Button
                variant="secondary"
                onClick={() =>
                  setChoices({
                    ...defaultChoices(country),
                    trading: '0',
                    leveraged: true,
                  })
                }
              >
                조건 모두 풀기
              </Button>
            }
          />
        </section>
      ) : (
        <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,440px)_minmax(0,1fr)]">
          <div>
            <ul
              aria-label="찾은 결과"
              className={cn(
                'bg-card flex flex-col gap-1 rounded-lg border p-2 transition-opacity',
                results.isPlaceholderData && 'opacity-50'
              )}
            >
              {items.map(item => (
                <Row
                  key={item.series_key}
                  item={item}
                  discovery={discovery}
                  baseName={name}
                  selected={item === selected}
                  onSelect={() => {
                    setChosen(item.series_key)
                    if (narrow)
                      chart.current?.scrollIntoView({ block: 'nearest' })
                  }}
                />
              ))}
            </ul>
            {rest > 0 && (
              <Button
                variant="secondary"
                disabled={results.isFetchingNextPage}
                onClick={() => void results.fetchNextPage()}
                className="mt-3 max-md:h-11 max-md:w-full"
              >
                {Math.min(rest, 30)}개 더 보기
              </Button>
            )}
          </div>
          <div ref={chart} className="scroll-mb-24 lg:sticky lg:top-20">
            <PairChart
              key={selected.series_key}
              base={discovery.base_series_key}
              name={name}
              item={selected}
            />
          </div>
        </div>
      )}
    </div>
  )
}

function Row({
  item,
  discovery,
  baseName,
  selected,
  onSelect,
}: {
  readonly item: DiscoveryItem
  readonly discovery: Discovery
  readonly baseName: string
  readonly selected: boolean
  readonly onSelect: () => void
}) {
  const { stock } = item
  return (
    <li
      className={cn(
        'relative flex items-center gap-3 rounded-md p-3',
        selected ? 'bg-brand-subtle' : 'hover:bg-surface-raised'
      )}
    >
      <span className="text-text-secondary w-5 shrink-0 text-center text-[13px] font-medium tabular-nums">
        {item.rank}
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          {/* 줄 어디를 눌러도 골라지게 단추를 줄만큼 넓힌다. */}
          <button
            type="button"
            aria-pressed={selected}
            onClick={onSelect}
            className="truncate text-sm font-semibold after:absolute after:inset-0 after:rounded-md"
          >
            {item.name}
          </button>
          <span className="text-text-secondary shrink-0 text-xs">
            {stock ? stock.ticker : '네이버'}
          </span>
          {stock && stock.product_type !== 'STOCK' && (
            <span className="bg-surface-raised shrink-0 rounded-full border px-2 text-[11px] leading-[18px] font-medium">
              {stock.product_type}
            </span>
          )}
        </div>
        <RelationSentence relation={item.relation} />
      </div>
      <SaveToggle item={item} discovery={discovery} baseName={baseName} />
    </li>
  )
}

/** 누르면 쌍 카드로 저장하고, 다시 누르면 지운다. */
function SaveToggle({
  item,
  discovery,
  baseName,
}: {
  readonly item: DiscoveryItem
  readonly discovery: Discovery
  readonly baseName: string
}) {
  const fromStock = discovery.target === 'KEYWORD'
  const base = discovery.base_series_key
  const collection = fromStock ? 'STOCKS' : 'KEYWORDS'
  const place = fromStock ? '내 종목' : '내 키워드'
  const pair = {
    interest_series_key: fromStock ? item.series_key : base,
    stock_series_key: fromStock ? base : item.series_key,
  }
  const cards = useCards(collection)
  const create = useCreateCard()
  const attach = useAttachCounterpart()
  const remove = useDeleteCard()
  const card = cards.data?.find(
    ({ keyword, stock }) =>
      keyword?.series_key === pair.interest_series_key &&
      stock?.series_key === pair.stock_series_key
  )
  // 상대 없이 저장해 둔 카드가 있으면 거기에 붙인다. 새로 저장하면 빈 카드가 따로 남는다.
  const single = cards.data?.find(({ keyword, stock }) =>
    fromStock
      ? stock?.series_key === base && !keyword
      : keyword?.series_key === base && !stock
  )
  const [attached, setAttached] = useState<string>()
  const label = fromStock ? item.name : baseName
  const save = async () => {
    if (single)
      try {
        const saved = await attach.mutateAsync({
          cardId: single.card_id,
          counterpart_series_key: item.series_key,
          ...(fromStock && { keyword_label: label }),
        })
        setAttached(saved.card_id)
        return
      } catch (error: unknown) {
        // 그사이 다른 상대가 붙었거나 지워졌으면 새 카드로 저장한다.
        if (
          !(error instanceof ApiError) ||
          !['COUNTERPART_ALREADY_SET', 'CARD_NOT_FOUND'].includes(error.code)
        )
          throw error
      }
    await create.mutateAsync({ collection, ...pair, keyword_label: label })
  }
  const undo = async (cardId: string) => {
    await remove.mutateAsync(cardId)
    if (cardId !== attached) return
    // 붙이기 전의 카드로 되돌린다.
    setAttached(undefined)
    await create.mutateAsync(
      fromStock
        ? { collection, stock_series_key: base }
        : { collection, interest_series_key: base, keyword_label: label }
    )
  }
  const full = [create.error, attach.error].some(
    error => error instanceof ApiError && error.code === 'SAVE_LIMIT_EXCEEDED'
  )
  return (
    <>
      <Button
        variant="secondary"
        size="icon"
        aria-pressed={card !== undefined}
        aria-label={`${item.name} ${place}에 저장`}
        disabled={
          !cards.data ||
          create.isPending ||
          attach.isPending ||
          remove.isPending
        }
        className="relative max-md:size-11"
        onClick={() =>
          void (card
            ? undo(card.card_id).then(
                () => toast(`${place}에서 뺐어요`),
                () => toast.error('빼지 못했어요. 다시 시도해 주세요.')
              )
            : save().then(
                () => toast.success(`${place}에 저장했어요`),
                (error: unknown) => {
                  if (
                    !(error instanceof ApiError) ||
                    error.code !== 'SAVE_LIMIT_EXCEEDED'
                  )
                    toast.error('저장하지 못했어요. 다시 시도해 주세요.')
                }
              ))
        }
      >
        {card ? <Check /> : <Plus />}
      </Button>
      {full && (
        <SaveLimitDialog
          keys={[pair.stock_series_key, pair.interest_series_key]}
          onClose={() => {
            create.reset()
            attach.reset()
          }}
        />
      )}
    </>
  )
}

function PairChart({
  base,
  name,
  item,
}: {
  readonly base: string
  readonly name: string
  readonly item: DiscoveryItem
}) {
  const [mode, setMode] = useChartMode()
  const [period, setPeriod] = useState<Period>('5y')
  const keys = useMemo(() => [base, item.series_key], [base, item.series_key])
  const { data, errors, refetch } = useSeriesSet(keys, 'week')
  useEffect(() => recordViews(keys), [keys])
  const lines = useMemo(
    () =>
      data.flatMap((series, index): ChartLine[] => {
        if (!series || series.points.length === 0) return []
        const look = {
          color: 'provider' in series ? 'interest' : 'price',
          style: 'solid',
        } as const
        const text = index === 0 ? name : item.name
        return 'provider' in series
          ? [interestLine(series, text, look)]
          : [{ ...priceLine(series, look), name: text }]
      }),
    [data, name, item.name]
  )
  const range = useMemo(() => periodRange(period), [period])
  const bounds = useMemo(() => periodRange('5y'), [])
  const error = errors.find(Boolean)
  const shown = data.filter(series => series !== undefined)
  return (
    <section
      aria-label="차트"
      className="bg-card flex flex-col gap-4 rounded-lg border p-6 max-md:p-4"
    >
      <div className="flex items-center justify-between gap-3">
        <h2 className="min-w-0 truncate text-base font-semibold">
          {name} × {item.name}
        </h2>
        <Segmented<ChartMode>
          label="보기 방식"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'overlay', label: '겹쳐', name: '겹쳐 보기' },
            { value: 'split', label: '나눠', name: '나눠 보기' },
          ]}
        />
      </div>
      {error ? (
        <LoadError
          error={error}
          title="차트를 불러오지 못했어요"
          description="잠시 뒤 다시 시도해 주세요"
          onRetry={() => void refetch()}
        />
      ) : lines.length < 2 ? (
        <Skeleton className="h-[364px]" />
      ) : (
        <>
          <SeriesChart
            lines={lines}
            layout={mode}
            range={range}
            bounds={bounds}
            onRangeChange={setPeriod}
            label={`${name}, ${item.name}의 흐름`}
          />
          <p className="text-text-tertiary text-xs">{sourceText(shown)}</p>
        </>
      )}
    </section>
  )
}
