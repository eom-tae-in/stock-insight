'use client'
import Link from 'next/link'
import { MiniChart } from '@/components/chart/mini-chart'
import { Skeleton } from '@/components/ui/skeleton'
import { useInterestSeries, usePriceSeries } from '@/lib/api/queries'
import { cardHref } from '@/lib/detail-view'
import { cardNames } from '@/lib/format'
import { cn } from '@/lib/utils'
import { describeChange, type Change } from '@/lib/weekly-changes'

const BADGES: Readonly<
  Record<Change['kind'], readonly [text: string, style: string]>
> = {
  DIVERGENCE: ['관심↑ 주가↓', 'bg-warning-subtle text-warning'],
  SURGE: ['관심 급등', 'bg-brand-subtle text-brand-text'],
  SLOWDOWN: ['관심 둔화', 'bg-surface-raised text-text-secondary border'],
}

export function ChangeCard({ change }: { readonly change: Change }) {
  const { card, kind } = change
  const { title, counterpart } = cardNames(card)
  const name = counterpart ? `${title} × ${counterpart}` : title
  const interest = useInterestSeries(card.keyword?.series_key)
  const price = usePriceSeries(card.stock?.series_key)
  const [text, style] = BADGES[kind]
  return (
    <article
      aria-label={name}
      className="bg-card hover:border-border-strong relative flex flex-col gap-3 rounded-lg border p-4"
    >
      <span
        className={cn(
          'w-fit rounded-full px-2 text-[11px] leading-[22px] font-semibold',
          style
        )}
      >
        {text}
      </span>
      <div className="flex-1">
        <h2 className="text-base leading-6 font-semibold">
          <Link
            href={cardHref(card)}
            prefetch={false}
            className="after:absolute after:inset-0 after:rounded-lg"
          >
            {name}
          </Link>
        </h2>
        <p className="text-text-secondary mt-1 text-[13px] leading-5">
          {describeChange(change)}
        </p>
      </div>
      {interest.data && (price.data || !card.stock || price.isError) ? (
        <MiniChart
          price={price.data}
          interest={interest.data}
          mode="overlay"
          label={`${name}의 최근 5년 흐름`}
        />
      ) : (
        <Skeleton className="h-24" />
      )}
    </article>
  )
}
