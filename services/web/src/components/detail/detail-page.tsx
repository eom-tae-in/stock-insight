'use client'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import dynamic from 'next/dynamic'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import {
  ChartLine as ChartIcon,
  ChevronDown,
  Ellipsis,
  Search,
  Hash,
  LoaderCircle,
  Plus,
  SearchX,
  Trash2,
  TriangleAlert,
} from 'lucide-react'
import { toast } from 'sonner'
import {
  CounterpartDialog,
  subjectOf,
} from '@/components/card/counterpart-dialog'
import { DeleteDialog } from '@/components/card/delete-dialog'
import {
  DailyLimitDialog,
  SaveLimitDialog,
} from '@/components/card/limit-dialogs'
import {
  interestLine,
  priceLine,
  type ChartLayout,
  type ChartLine,
} from '@/components/chart/model'
import { showsAverage } from '@/components/chart/option'
import { PeriodControls } from '@/components/chart/period-controls'
import { KeywordIcon, StockIcon } from '@/components/common/entity-icon'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { PageTitle } from '@/components/layout/page-title'
import { KeywordConditions } from '@/components/preview/keyword-conditions'
import {
  InterestNow,
  InterestYoy,
  PriceGap,
  PriceMetrics,
} from '@/components/preview/metrics'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Segmented } from '@/components/ui/segmented'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError, queryString } from '@/lib/api/client'
import {
  isCollecting,
  recordViews,
  useCards,
  useCollect,
  useCreateCard,
  usePairRelation,
  useSeriesSet,
  useStockSearch,
  type AnySeries,
} from '@/lib/api/queries'
import { discoverHref, MAX_ADDED } from '@/lib/detail-view'
import {
  describeConditions,
  interestName,
  marketName,
  providerName,
  shortDate,
} from '@/lib/format'
import { periodRange } from '@/lib/period'
import { describeRelation } from '@/lib/relation'
import { isInterestKey } from '@/lib/series'
import { sourceText } from '@/lib/source'
import type { Collection, InterestSeries, PriceSeries } from '@/lib/types'
import { ExportMenu } from './export-menu'
import { PriceNow } from './price-now'
import { RelationPanel } from './relation-panel'
import { SeriesPills, type Pill } from './series-pills'
import { TargetPicker, type Target } from './target-picker'
import { useDetailView } from './use-detail-view'

const SeriesChart = dynamic(
  () =>
    import('@/components/chart/series-chart').then(
      module => module.SeriesChart
    ),
  { ssr: false, loading: () => <Skeleton className="h-[364px]" /> }
)

const KEYWORD_COLORS = ['interest', 'keyword-2', 'keyword-3'] as const
const STOCK_STYLES = ['solid', 'dashed', 'dotted'] as const
const HOME = {
  STOCKS: { href: '/stocks', name: '내 종목', other: '키워드' },
  KEYWORDS: { href: '/keywords', name: '내 키워드', other: '종목' },
} as const

/** 키워드는 색으로, 종목은 선 모양으로 나눈다. 순서가 곧 색이다. */
function looksOf(keys: readonly string[]) {
  let keywords = 0
  let stocks = 0
  return keys.map(key =>
    isInterestKey(key)
      ? {
          color: KEYWORD_COLORS[keywords++ % KEYWORD_COLORS.length],
          style: 'solid' as const,
        }
      : {
          color: 'price',
          style: STOCK_STYLES[stocks++ % STOCK_STYLES.length],
        }
  )
}

export function DetailPage({
  collection,
}: {
  readonly collection: Collection
}) {
  const view = useDetailView()
  const matches =
    view && isInterestKey(view.base) === (collection === 'KEYWORDS')
  if (!matches)
    return (
      <Panel>
        <Message
          icon={SearchX}
          title="주소가 올바르지 않아요"
          description="카드 목록에서 다시 열어 주세요"
        />
      </Panel>
    )
  return <Detail key={view.base} collection={collection} view={view} />
}

type View = NonNullable<ReturnType<typeof useDetailView>>

function Detail({
  collection,
  view,
}: {
  readonly collection: Collection
  readonly view: View
}) {
  const router = useRouter()
  const home = HOME[collection]
  const stocks = collection === 'STOCKS'
  const { base, pair, added, layout, interval, update } = view

  const cards = useCards(collection)
  const labels = useSavedLabels()
  const [picked, setPicked] = useState<Readonly<Record<string, string>>>({})
  const card = cards.data?.find(item => {
    const [mine, other] = stocks
      ? [item.stock, item.keyword]
      : [item.keyword, item.stock]
    return mine?.series_key === base && other?.series_key === pair
  })

  const keys = useMemo(() => [base, ...added], [base, added])
  const weekly = useSeriesSet(pair ? [base, pair] : [base], 'week')
  const chart = useSeriesSet(keys, interval)
  const [baseWeek, pairWeek] = weekly.data
  const nameOf = (key: string) =>
    labels.get(key) ??
    picked[key] ??
    seriesName([...chart.data, ...weekly.data].find(s => s?.series_key === key))
  const name = nameOf(base) ?? ''
  const pairName = pair ? nameOf(pair) : undefined

  const relationPair = pair
    ? {
        interest_series_key: stocks ? pair : base,
        stock_series_key: stocks ? base : pair,
      }
    : null
  const relation = usePairRelation(relationPair).data
  const collect = useCollectMissing(chart.data, key =>
    update({ added: added.filter(item => item !== key) })
  )

  const viewed = keys.join('\n')
  useEffect(() => recordViews(viewed.split('\n')), [viewed])

  const [highlighted, setHighlighted] = useState<string>()
  const [dialog, setDialog] = useState<'delete' | 'pick' | null>(null)
  const [conditionsOpen, setConditionsOpen] = useState(false)
  const looks = useMemo(() => looksOf(keys), [keys])
  const chartNames = keys.map((key, index) => {
    const own = nameOf(key)
    const series = chart.data[index]
    if (own === undefined || !series || !('provider' in series)) return own
    const twice = keys.some(
      other => other !== key && isInterestKey(other) && nameOf(other) === own
    )
    return interestName(own, series.provider, series.conditions, twice)
  })
  const names = chartNames.map(text => text ?? '').join('\n')
  const lines = useMemo(() => {
    const list = names.split('\n')
    return chart.data.flatMap((series, index): ChartLine[] =>
      !series || series.points.length === 0
        ? []
        : 'provider' in series
          ? [interestLine(series, list[index], looks[index])]
          : [{ ...priceLine(series, looks[index]), name: list[index] }]
    )
  }, [chart.data, looks, names])
  const range = useMemo(() => periodRange(view.period), [view.period])
  const bounds = useMemo(() => periodRange('5y'), [])

  const pills: Pill[] = keys.map((key, index) => ({
    key,
    name: chartNames[index] ?? '불러오는 중',
    look: looks[index],
    loading: !chart.data[index] || isCollecting(chart.data[index].state),
  }))
  const shown = chart.data.filter(series => series !== undefined)
  const baseReady = lines[0]?.key === base
  const onlyPair = added.length === 1 && added[0] === pair
  const error = weekly.errors[0] ?? chart.errors.find(Boolean) ?? null

  const add = ({ key, label }: Target) => {
    setPicked({ ...picked, [key]: label })
    update({ added: [...added, key] })
  }

  const actions = baseReady && (
    <>
      <ExportMenu
        content={{
          lines,
          layout,
          range,
          interval,
          relation: relation && onlyPair ? describeRelation(relation) : null,
          source: sourceText(shown),
        }}
        series={shown}
        range={range}
        link={view.link}
        className="max-md:h-11 max-md:flex-1"
      />
      {cards.isSuccess && !card && (
        <SaveButton
          collection={collection}
          base={base}
          pair={pair}
          labels={{ base: name, pair: pairName }}
        />
      )}
      <Button asChild className="max-md:h-11 max-md:flex-1">
        <Link href={discoverHref(collection, base)} prefetch={false}>
          <Search aria-hidden />
          관계 높은 {home.other} 찾기
        </Link>
      </Button>
    </>
  )

  return (
    <div className="flex flex-col gap-5 max-md:gap-4">
      <PageTitle text={name} parentHref={home.href} parentText={home.name} />
      <header className="flex items-center gap-3.5">
        <Identity
          series={baseWeek}
          name={name}
          pairName={pairName}
          collection={collection}
          onConditions={
            stocks ? undefined : () => setConditionsOpen(!conditionsOpen)
          }
          conditionsOpen={conditionsOpen}
        />
        <div className="flex shrink-0 items-center gap-2">
          <div className="flex gap-2 max-md:hidden">{actions}</div>
          {card && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="secondary"
                  size="icon"
                  aria-label="카드 메뉴"
                  className="max-md:size-10"
                >
                  <Ellipsis />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-52">
                <DropdownMenuItem onSelect={() => setDialog('pick')}>
                  <Plus />
                  {pair
                    ? `다른 ${home.other}와도 짝짓기`
                    : `함께 볼 ${home.other} 고르기`}
                </DropdownMenuItem>
                <DropdownMenuItem
                  variant="destructive"
                  onSelect={() => setDialog('delete')}
                >
                  <Trash2 /> 카드 지우기
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
      </header>

      {conditionsOpen && baseWeek && 'provider' in baseWeek && (
        <div className="flex flex-col gap-2">
          <KeywordConditions
            request={{
              provider: baseWeek.provider,
              keyword: name,
              ...baseWeek.conditions,
            }}
            onChange={next =>
              router.push(`/preview/keyword${queryString(next)}`)
            }
          />
          <p className="text-text-tertiary text-xs">
            조건을 바꾸면 다른 키워드로 봐요. 저장하면 카드가 하나 더 생겨요.
          </p>
        </div>
      )}
      {stocks && <PriceNow seriesKey={base} />}

      {!pair ? (
        <Bar text={`함께 볼 ${home.other}를 고르면 관계를 알려 드려요`}>
          {card && (
            <Button variant="secondary" onClick={() => setDialog('pick')}>
              <Plus /> 함께 볼 {home.other} 고르기
            </Button>
          )}
        </Bar>
      ) : relation && relationPair ? (
        <RelationPanel pair={relationPair} relation={relation} />
      ) : (
        <Bar
          text={
            weekly.data.every(series => series?.points.length)
              ? '관계를 계산하고 있어요'
              : '다 모으면 관계를 알려 드려요'
          }
        />
      )}

      {baseWeek && baseWeek.points.length > 0 && (
        <div className="grid grid-cols-2 gap-4 max-md:order-last max-md:gap-3 lg:auto-cols-fr lg:grid-flow-col lg:grid-cols-none">
          {'provider' in baseWeek ? (
            <>
              <InterestYoy series={baseWeek} />
              <InterestNow series={baseWeek} />
              {pairWeek && !('provider' in pairWeek) && (
                <PriceGap
                  series={pairWeek}
                  label={`${pairName ?? '종목'} 13주선 괴리`}
                />
              )}
            </>
          ) : (
            <>
              <PriceMetrics series={baseWeek} />
              {pairWeek && 'provider' in pairWeek && (
                <InterestYoy series={pairWeek} />
              )}
            </>
          )}
        </div>
      )}

      <section
        aria-label="차트"
        className="bg-card flex flex-col gap-4 rounded-lg border p-6 max-md:p-4"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <SeriesPills
              pills={pills}
              highlighted={highlighted}
              onHighlight={setHighlighted}
              onRemove={key => {
                setHighlighted(undefined)
                update({ added: added.filter(item => item !== key) })
              }}
            />
            {added.length < MAX_ADDED ? (
              <TargetPicker shown={keys} onAdd={add} />
            ) : (
              <span className="text-text-secondary text-xs">
                3개까지 함께 볼 수 있어요
              </span>
            )}
          </div>
          {added.length > 0 && (
            <Segmented<ChartLayout>
              label="보기 방식"
              value={layout}
              onChange={view.setLayout}
              options={
                added.length > 1
                  ? [
                      { value: 'overlay', label: '겹쳐', name: '겹쳐 보기' },
                      { value: 'split', label: '나눠', name: '나눠 보기' },
                      { value: 'list', label: '나열', name: '나열해서 보기' },
                    ]
                  : [
                      { value: 'overlay', label: '겹쳐 보기' },
                      { value: 'split', label: '나눠 보기' },
                    ]
              }
              className="max-sm:w-full max-sm:[&>*]:flex-1"
            />
          )}
        </div>
        <PeriodControls
          period={view.period}
          interval={interval}
          onPeriod={period => update({ period })}
          onInterval={view.setInterval}
        />
        <Delays series={shown} />
        {error && !baseReady ? (
          <LoadError
            error={error}
            title="차트를 불러오지 못했어요"
            description="저장한 카드는 그대로 있어요. 잠시 뒤 다시 시도해 주세요."
            onRetry={() => void chart.refetch()}
          />
        ) : !chart.data[0] ? (
          <Skeleton className="h-[364px]" />
        ) : !baseReady ? (
          <Waiting series={chart.data[0]} />
        ) : (
          <SeriesChart
            lines={lines}
            layout={layout === 'list' && lines.length < 2 ? 'overlay' : layout}
            range={range}
            bounds={bounds}
            highlighted={highlighted}
            onRangeChange={period => update({ period })}
            label={`${lines.map(line => line.name).join(', ')}의 흐름`}
          />
        )}
        <Notes lines={lines} pills={pills} range={range} />
        {baseReady && (
          <p className="text-text-tertiary text-xs">{sourceText(shown)}</p>
        )}
      </section>

      <div className="order-last flex flex-wrap gap-2 md:hidden">{actions}</div>

      {card && dialog === 'delete' && (
        <DeleteDialog
          card={card}
          onClose={() => setDialog(null)}
          onDeleted={() => router.push(home.href)}
        />
      )}
      {card && dialog === 'pick' && (
        <CounterpartDialog
          subject={subjectOf(card)}
          attachTo={pair ? undefined : card.card_id}
          onClose={() => setDialog(null)}
          onSaved={saved => {
            const other = stocks ? saved.keyword : saved.stock
            if (other)
              update({ pair: other.series_key, added: [other.series_key] })
          }}
        />
      )}
      {collect.limit && (
        <DailyLimitDialog
          quota={collect.limit.detail.quota}
          onClose={collect.close}
        />
      )}
    </div>
  )
}

const seriesName = (series: AnySeries | undefined) =>
  series && ('provider' in series ? series.keyword : series.name)

/** 저장한 카드의 이름. 키워드는 사용자가 적은 대로 보여 준다. */
function useSavedLabels(): ReadonlyMap<string, string> {
  const stocks = useCards('STOCKS')
  const keywords = useCards('KEYWORDS')
  return new Map(
    [...(stocks.data ?? []), ...(keywords.data ?? [])].flatMap(
      ({ stock, keyword }) => [
        ...(stock ? [[stock.series_key, stock.name] as const] : []),
        ...(keyword ? [[keyword.series_key, keyword.label] as const] : []),
      ]
    )
  )
}

/** 차트에 붙였는데 모은 적 없는 시계열을 한 번씩 모은다. 모을 수 없으면 차트에서 뺀다. */
function useCollectMissing(
  series: readonly (AnySeries | undefined)[],
  onRefused: (key: string) => void
) {
  const { mutateAsync } = useCollect('COMPARE')
  const [limit, setLimit] = useState<ApiError | null>(null)
  const asked = useRef(new Set<string>())
  const refuse = useRef(onRefused)
  useEffect(() => {
    refuse.current = onRefused
  })
  const missing = series
    .filter(item => item?.state === 'NOT_COLLECTED')
    .map(item => item?.series_key)
    .join('\n')
  useEffect(() => {
    for (const key of missing.split('\n').filter(Boolean)) {
      if (asked.current.has(key)) continue
      asked.current.add(key)
      mutateAsync(key).catch((error: unknown) => {
        asked.current.delete(key)
        refuse.current(key)
        if (!(error instanceof ApiError)) throw error
        if (error.code === 'DAILY_LIMIT_EXCEEDED') setLimit(error)
        else
          toast.error(
            error.code === 'OVERSEAS_KEYWORD_NOT_COLLECTED'
              ? '해외 키워드는 이미 모으고 있는 것만 함께 볼 수 있어요'
              : '함께 볼 데이터를 모으지 못했어요. 잠시 뒤 다시 해 주세요.'
          )
      })
    }
  }, [missing, mutateAsync])
  return { limit, close: () => setLimit(null) }
}

function Identity({
  series,
  name,
  pairName,
  collection,
  onConditions,
  conditionsOpen,
}: {
  readonly series: AnySeries | undefined
  readonly name: string
  readonly pairName?: string
  readonly collection: Collection
  readonly onConditions?: () => void
  readonly conditionsOpen: boolean
}) {
  const isStock = collection === 'STOCKS'
  const search = useStockSearch(isStock ? name : '', 50)
  const stock = search.data?.find(
    item => item.series_key === series?.series_key
  )
  const PairIcon = isStock ? Hash : ChartIcon
  return (
    <>
      {isStock ? (
        <StockIcon size="lg" name={name} ticker={stock?.ticker ?? name} />
      ) : (
        <KeywordIcon size="lg" />
      )}
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <h1 className="min-w-0 truncate text-2xl leading-8 font-semibold">
            {name}
          </h1>
          {pairName && (
            <span className="bg-card text-text-secondary flex h-[26px] min-w-0 items-center gap-1 rounded-full border px-2 text-xs font-medium">
              <PairIcon aria-hidden className="size-3 shrink-0" />
              <span className="truncate">{pairName}</span>
            </span>
          )}
        </div>
        <p className="text-text-secondary mt-0.5 flex min-h-5 items-center gap-1 text-[13px] leading-5">
          {series && 'provider' in series
            ? `${providerName(series.provider)} · ${describeConditions(series.conditions ?? {})}`
            : stock && `${stock.ticker} · ${marketName(stock.market)}`}
          {onConditions && series && (
            <button
              type="button"
              aria-expanded={conditionsOpen}
              onClick={onConditions}
              className="hover:text-foreground ml-1 flex items-center gap-0.5 underline-offset-2 hover:underline max-md:h-10"
            >
              고급 조건
              <ChevronDown
                aria-hidden
                className={`size-3.5 ${conditionsOpen ? 'rotate-180' : ''}`}
              />
            </button>
          )}
        </p>
      </div>
    </>
  )
}

/** 남이 준 링크로 연 화면. 내 보관함에 그대로 저장한다. */
function SaveButton({
  collection,
  base,
  pair,
  labels,
}: {
  readonly collection: Collection
  readonly base: string
  readonly pair?: string
  readonly labels: { readonly base: string; readonly pair?: string }
}) {
  const create = useCreateCard()
  const full =
    create.error instanceof ApiError &&
    create.error.code === 'SAVE_LIMIT_EXCEEDED'
  return (
    <>
      <Button
        variant="secondary"
        disabled={create.isPending}
        className="max-md:h-11 max-md:flex-1"
        onClick={() =>
          create.mutate(
            collection === 'STOCKS'
              ? {
                  collection,
                  stock_series_key: base,
                  ...(pair && {
                    interest_series_key: pair,
                    keyword_label: labels.pair,
                  }),
                }
              : {
                  collection,
                  interest_series_key: base,
                  keyword_label: labels.base,
                  ...(pair && { stock_series_key: pair }),
                },
            {
              onSuccess: () =>
                toast.success(`${HOME[collection].name}에 저장했어요`),
              onError: error => {
                if (
                  !(error instanceof ApiError) ||
                  error.code !== 'SAVE_LIMIT_EXCEEDED'
                )
                  toast.error('저장하지 못했어요. 잠시 뒤 다시 시도해 주세요.')
              },
            }
          )
        }
      >
        <Plus /> {HOME[collection].name}에 저장
      </Button>
      {full && (
        <SaveLimitDialog
          keys={pair ? [base, pair] : [base]}
          onClose={create.reset}
        />
      )}
    </>
  )
}

function Delays({ series }: { readonly series: readonly AnySeries[] }) {
  const late = series.filter(
    item =>
      item.points.length > 0 &&
      ['DELAYED', 'FAILED', 'WAITING_QUOTA'].includes(item.state)
  )
  if (late.length === 0) return null
  const prices = late.filter(item => !('provider' in item)).length
  const what =
    prices === late.length ? '주가' : prices === 0 ? '관심도' : '주가와 관심도'
  const until = late.map(item => item.range.end ?? '').sort()[0]
  return (
    <div
      role="status"
      className="bg-warning-subtle flex items-start gap-3 rounded-md px-4 py-3 text-[13px] leading-5"
    >
      <TriangleAlert aria-hidden className="text-warning mt-0.5 size-4" />
      <div>
        <p className="font-semibold">{what} 갱신이 늦어지고 있어요</p>
        <p className="text-text-secondary">
          {until && `${shortDate(until)}까지의 데이터를 보여 드려요. `}
          들어오는 대로 자동으로 바뀌어요.
        </p>
      </div>
    </div>
  )
}

function Notes({
  lines,
  pills,
  range,
}: {
  readonly lines: readonly ChartLine[]
  readonly pills: readonly Pill[]
  readonly range: { readonly from: string; readonly to: string }
}) {
  const count = (kind: ChartLine['kind']) =>
    lines.filter(line => line.kind === kind).length
  const waiting = pills.filter(pill => pill.loading).map(pill => pill.name)
  const notes = [
    waiting.length > 0 &&
      lines.length > 0 &&
      `${waiting.join(', ')} 데이터를 모으고 있어요. 다 모으면 차트에 나와요.`,
    count('interest') > 1 &&
      '키워드마다 최고점이 100이에요. 키워드끼리 검색량 크기를 비교한 값은 아니에요.',
    count('price') > 1 && '주가는 기간 첫날을 100으로 맞춰 비교해요.',
    lines.some(line => showsAverage(line, range)) &&
      '진한 선은 7일 평균, 흐린 선은 하루하루 값이에요.',
  ].filter(note => note !== false)
  if (notes.length === 0) return null
  return (
    <div className="text-text-secondary flex flex-col gap-1 text-xs">
      {notes.map(note => (
        <p key={note}>{note}</p>
      ))}
    </div>
  )
}

function Waiting({
  series,
}: {
  readonly series: PriceSeries | InterestSeries
}) {
  if (isCollecting(series.state))
    return (
      <Message
        icon={LoaderCircle}
        spin
        title="5년치 데이터를 모으고 있어요"
        description="보통 1분 안에 끝나요. 다른 화면에 다녀와도 계속 모아요."
      />
    )
  if (series.state === 'WAITING_QUOTA')
    return (
      <Message
        icon={LoaderCircle}
        tone="warning"
        title="모으려고 기다리고 있어요"
        description="지금은 모을 수 있는 양이 다 찼어요. 자리가 나면 알아서 모아요."
      />
    )
  return (
    <Message
      icon={SearchX}
      title={
        'provider' in series ? '검색량이 너무 적어요' : '주가를 모으지 못했어요'
      }
      description="지금은 보여 드릴 데이터가 없어요"
    />
  )
}

function Bar({
  text,
  children,
}: {
  readonly text: string
  readonly children?: ReactNode
}) {
  return (
    <div className="bg-card flex min-h-[58px] flex-wrap items-center justify-between gap-2 rounded-lg border px-5 py-2.5 text-sm font-medium">
      {text}
      {children}
    </div>
  )
}

function Panel({ children }: { readonly children: ReactNode }) {
  return <div className="bg-card rounded-lg border py-8">{children}</div>
}
