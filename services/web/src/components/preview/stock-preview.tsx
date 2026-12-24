'use client'
import { StockIcon } from '@/components/common/entity-icon'
import { LoadError } from '@/components/common/load-error'
import { priceLine } from '@/components/chart/model'
import { Skeleton } from '@/components/ui/skeleton'
import { useStockSearch, type AnySeries } from '@/lib/api/queries'
import { marketName } from '@/lib/format'
import type { PriceSeries } from '@/lib/types'
import { PriceMetrics } from './metrics'
import { PreviewFrame } from './preview-frame'

const toLine = (series: AnySeries) =>
  priceLine(series as PriceSeries, { color: 'price', style: 'solid' })

/** 주소에는 키와 종목 코드만 있다. 이름과 시장은 종목 검색으로 다시 확인한다. */
export function StockPreview({
  seriesKey,
  ticker,
}: {
  readonly seriesKey: string
  readonly ticker: string
}) {
  const search = useStockSearch(ticker, 50)
  const stock = search.data?.find(item => item.series_key === seriesKey)
  if (search.isPending) return <Skeleton className="h-[480px] rounded-lg" />
  if (!stock)
    return (
      <LoadError
        error={search.error}
        title="종목을 찾지 못했어요"
        description="거래가 끝났거나 주소가 바뀐 종목이에요. 다시 검색해 주세요."
        onRetry={() => void search.refetch()}
      />
    )
  return (
    <PreviewFrame
      subject={{ collection: 'STOCKS', seriesKey, name: stock.name }}
      icon={<StockIcon size="lg" name={stock.name} ticker={stock.ticker} />}
      subtitle={`${stock.ticker} · ${marketName(stock.market)}`}
      metrics={series => <PriceMetrics series={series as PriceSeries} />}
      toLine={toLine}
    />
  )
}
