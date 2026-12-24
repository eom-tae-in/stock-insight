'use client'
import { Skeleton } from '@/components/ui/skeleton'
import { usePriceSeries } from '@/lib/api/queries'
import { formatPercent, formatPrice, shortDate } from '@/lib/format'
import { cn } from '@/lib/utils'

/** 마지막 종가와 전 거래일보다 오르내린 값 */
export function PriceNow({ seriesKey }: { readonly seriesKey: string }) {
  const { data, isPending } = usePriceSeries(seriesKey, 'day')
  if (isPending) return <Skeleton className="h-9 w-64" />
  const last = data?.points.at(-1)
  const before = data?.points.at(-2)
  if (!data || !last) return null
  const change = before ? last.close - before.close : 0
  const sign = change > 0 ? '+' : change < 0 ? '-' : ''
  return (
    <p className="flex flex-wrap items-baseline gap-x-2.5">
      <span className="text-[28px] leading-9 font-semibold tracking-[-0.02em]">
        {formatPrice(last.close, data.currency)}
      </span>
      {before && (
        <span
          className={cn(
            'text-text-secondary text-sm font-medium',
            change > 0 && 'text-up',
            change < 0 && 'text-down'
          )}
        >
          {sign}
          {formatPrice(Math.abs(change), data.currency).replace(/^[₩$]/, '')} (
          {formatPercent((change / before.close) * 100, 2)})
        </span>
      )}
      <span className="text-text-tertiary text-xs">
        {shortDate(last.date)} 종가
      </span>
    </p>
  )
}
