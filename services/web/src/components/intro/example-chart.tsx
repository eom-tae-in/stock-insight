'use client'
import { useMemo, useState } from 'react'
import dynamic from 'next/dynamic'
import type { ChartLayout } from '@/components/chart/model'
import { Skeleton } from '@/components/ui/skeleton'
import { exampleLines } from './example-data'

const SeriesChart = dynamic(
  () =>
    import('@/components/chart/series-chart').then(
      module => module.SeriesChart
    ),
  { ssr: false, loading: () => <Skeleton className="h-[364px]" /> }
)

/** 지어낸 값으로 그린 차트. 실제 화면과 같은 차트라 끌고 확대할 수 있다. */
export function ExampleChart({
  layout = 'overlay',
  count = 2,
}: {
  readonly layout?: ChartLayout
  /** 앞에서부터 그릴 선의 수 */
  readonly count?: number
}) {
  const [all] = useState(exampleLines)
  const lines = useMemo(() => all.slice(0, count), [all, count])
  const [bounds] = useState(() => ({
    from: all[0].points[0].start,
    to: all[0].points[all[0].points.length - 1].end,
  }))
  const [range, setRange] = useState(bounds)
  return (
    <>
      <SeriesChart
        lines={lines}
        layout={layout}
        range={range}
        bounds={bounds}
        onRangeChange={setRange}
        label={`${lines.map(line => line.name).join(', ')}의 예시 차트`}
      />
      <p className="text-text-tertiary mt-3 text-xs">
        지어낸 예시 데이터예요. 실제 주가와 검색량이 아니에요.
      </p>
    </>
  )
}
