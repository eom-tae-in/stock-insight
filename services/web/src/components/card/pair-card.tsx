'use client'
import { useState } from 'react'
import Link from 'next/link'
import { useRouter } from 'next/navigation'
import {
  ChartLine,
  Ellipsis,
  Hash,
  Layers,
  LoaderCircle,
  Plus,
  Rows2,
  Trash2,
} from 'lucide-react'
import { KeywordIcon, StockIcon } from '@/components/common/entity-icon'
import { MiniChart } from '@/components/chart/mini-chart'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Skeleton } from '@/components/ui/skeleton'
import {
  isCollecting,
  useInterestSeries,
  usePriceSeries,
} from '@/lib/api/queries'
import { detailHref } from '@/lib/detail-view'
import { cardNames, shortDate } from '@/lib/format'
import type { Card, Relation } from '@/lib/types'
import { useChartMode, type ChartMode } from '@/lib/use-chart-mode'
import { useInView } from '@/lib/use-in-view'
import { cn } from '@/lib/utils'
import { RelationSentence } from './relation-sentence'

export function PairCard({
  card,
  relation,
  onDelete,
  onPick,
}: {
  readonly card: Card
  readonly relation?: Relation
  readonly onDelete: () => void
  /** 단독 카드에 상대를 붙이거나, 같은 주인공으로 카드를 더 만든다. */
  readonly onPick: () => void
}) {
  const { ref, seen } = useInView()
  const router = useRouter()
  const href = hrefOf(card)
  const [saved, setSaved] = useChartMode()
  const [mode, setMode] = useState<ChartMode | null>(null)
  const { title, counterpart } = cardNames(card)
  const other = card.collection === 'STOCKS' ? '키워드' : '종목'
  const price = usePriceSeries(card.stock?.series_key, 'week', seen)
  const interest = useInterestSeries(card.keyword?.series_key, 'week', seen)

  const parts = [
    ...(card.stock ? [price] : []),
    ...(card.keyword ? [interest] : []),
  ]
  const failed = parts.find(part => part.isError)
  const loading = !failed && parts.some(part => !part.data)
  const collecting = parts.some(
    part => part.data && isCollecting(part.data.state)
  )
  const empty = parts.some(part => part.data?.points.length === 0)
  const delayed = parts.some(
    part =>
      part.data &&
      part.data.points.length > 0 &&
      ['DELAYED', 'FAILED', 'WAITING_QUOTA'].includes(part.data.state)
  )
  const until = [
    price.data?.range.end && `주가 ${shortDate(price.data.range.end)}까지`,
    interest.data?.range.end &&
      `관심도 ${shortDate(interest.data.range.end)}까지`,
  ].filter(Boolean)
  const shownMode = mode ?? saved

  return (
    <article
      ref={ref}
      aria-label={counterpart ? `${title} × ${counterpart}` : title}
      className="bg-card hover:border-border-strong relative flex min-h-[260px] flex-col gap-3 rounded-lg border p-4"
    >
      <header className="flex items-center gap-2.5">
        {card.collection === 'STOCKS' && card.stock ? (
          <StockIcon name={card.stock.name} ticker={card.stock.ticker} />
        ) : (
          <KeywordIcon />
        )}
        <h2 className="min-w-0 truncate text-base leading-6 font-semibold">
          {/* 카드 어디를 눌러도 열리게 링크를 카드만큼 넓힌다. */}
          <Link
            href={href}
            aria-label={counterpart ? `${title} × ${counterpart}` : title}
            className="after:absolute after:inset-0 after:rounded-lg"
          >
            {title}
          </Link>
        </h2>
        {counterpart && (
          <span className="bg-surface-raised text-text-secondary flex h-6 min-w-0 shrink items-center gap-1 rounded-full px-2 text-xs font-medium">
            {card.collection === 'STOCKS' ? (
              <Hash aria-hidden className="size-3 shrink-0" />
            ) : (
              <ChartLine aria-hidden className="size-3 shrink-0" />
            )}
            <span className="truncate">{counterpart}</span>
          </span>
        )}
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={`${title} 카드 메뉴`}
              className="text-text-secondary relative ml-auto max-md:size-10"
            >
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-52">
            <DropdownMenuItem onSelect={onPick}>
              <Plus />
              {counterpart
                ? `다른 ${other}와도 짝짓기`
                : `함께 볼 ${other} 고르기`}
            </DropdownMenuItem>
            <DropdownMenuItem variant="destructive" onSelect={onDelete}>
              <Trash2 /> 카드 지우기
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </header>

      {!counterpart ? (
        <Button
          variant="secondary"
          size="sm"
          onClick={onPick}
          className="relative w-fit max-md:h-10"
        >
          <Plus /> 함께 볼 {other} 고르기
        </Button>
      ) : relation && !(empty && collecting) ? (
        <RelationSentence relation={relation} />
      ) : (
        <p className="text-text-secondary flex min-h-[30px] items-center text-[13px] font-medium">
          다 모으면 관계를 알려 드려요
        </p>
      )}

      {/* 값을 보려면 차트가 링크 위에 있어야 한다. 누르면 똑같이 연다. */}
      <div
        className="relative flex-1 cursor-pointer"
        onClick={() => !failed && router.push(href)}
      >
        {failed ? (
          <Note>
            차트를 불러오지 못했어요
            <Button
              variant="ghost"
              size="sm"
              onClick={() => parts.forEach(part => void part.refetch())}
            >
              다시 시도
            </Button>
          </Note>
        ) : loading ? (
          <Skeleton className="h-24" />
        ) : empty ? (
          <Note>
            {collecting ? (
              <>
                <LoaderCircle
                  aria-hidden
                  className="text-brand-text size-5 animate-spin motion-reduce:animate-none"
                />
                5년치 데이터를 모으고 있어요
              </>
            ) : parts.some(part => part.data?.state === 'WAITING_QUOTA') ? (
              '오늘 모을 수 있는 양이 차서 기다리고 있어요'
            ) : (
              '보여 드릴 데이터가 없어요'
            )}
          </Note>
        ) : (
          <MiniChart
            price={price.data}
            interest={interest.data}
            mode={shownMode}
            label={`${[title, counterpart].filter(Boolean).join('와 ')}의 최근 5년 흐름`}
          />
        )}
      </div>

      <footer className="flex min-h-7 items-center gap-2">
        {delayed && (
          <span className="bg-warning-subtle text-warning rounded-full px-2 text-[11px] leading-5 font-semibold">
            갱신 지연
          </span>
        )}
        <span className="text-text-tertiary min-w-0 flex-1 truncate text-xs">
          {empty && collecting ? '방금 저장했어요' : until.join(' · ')}
        </span>
        {counterpart && !empty && !failed && (
          <ModeToggle
            mode={shownMode}
            onChange={next => {
              setMode(next)
              setSaved(next)
            }}
          />
        )}
      </footer>
    </article>
  )
}

function hrefOf({ collection, stock, keyword }: Card): string {
  const [base, pair] =
    collection === 'STOCKS' ? [stock, keyword] : [keyword, stock]
  return detailHref(collection, base?.series_key ?? '', pair?.series_key)
}

function Note({ children }: { readonly children: React.ReactNode }) {
  return (
    <div className="bg-surface-sunken text-text-secondary flex h-24 flex-col items-center justify-center gap-2 rounded-md text-[13px]">
      {children}
    </div>
  )
}

const MODES = [
  { value: 'overlay', name: '겹쳐 보기', icon: Layers },
  { value: 'split', name: '나눠 보기', icon: Rows2 },
] as const

function ModeToggle({
  mode,
  onChange,
}: {
  readonly mode: ChartMode
  readonly onChange: (mode: ChartMode) => void
}) {
  return (
    <div className="relative flex gap-0.5">
      {MODES.map(({ value, name, icon: Icon }) => (
        <button
          key={value}
          type="button"
          aria-label={name}
          aria-pressed={mode === value}
          title={name}
          onClick={() => onChange(value)}
          className={cn(
            'flex h-6 w-7 items-center justify-center rounded-[6px] max-md:h-9 max-md:w-10',
            mode === value
              ? 'bg-surface-raised text-foreground'
              : 'text-text-tertiary hover:text-foreground'
          )}
        >
          <Icon aria-hidden className="size-3.5" />
        </button>
      ))}
    </div>
  )
}
