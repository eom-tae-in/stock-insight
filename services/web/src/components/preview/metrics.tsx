import { formatInterest, formatPercent, formatPrice } from '@/lib/format'
import type { InterestSeries, PriceSeries } from '@/lib/types'
import { MetricCard } from './metric-card'

/** 주 단위 시계열의 마지막 값으로 만든다. 계산은 데이터를 가진 서비스가 끝내서 준다. */
export function PriceMetrics({ series }: { readonly series: PriceSeries }) {
  const last = series.points.at(-1)
  const yoy = last?.yoy_percent ?? null
  return (
    <>
      <MetricCard
        label="13주 이동평균"
        value={
          last?.average == null
            ? null
            : formatPrice(last.average, series.currency)
        }
        note={
          last?.average == null
            ? '상장한 지 13주가 안 됐어요'
            : '최근 13주 종가 평균'
        }
      />
      <PriceGap series={series} />
      <MetricCard
        label="주가 52주 YoY"
        value={yoy === null ? null : formatPercent(yoy)}
        tone={yoy !== null && yoy < 0 ? 'down' : 'up'}
        note={
          yoy === null
            ? '1년 전과 비교할 데이터가 없어요'
            : '13주 평균을 1년 전과 비교'
        }
      />
    </>
  )
}

export function PriceGap({
  series,
  label = '13주선 괴리',
}: {
  readonly series: PriceSeries
  readonly label?: string
}) {
  const gap = series.points.at(-1)?.gap_percent ?? null
  return (
    <MetricCard
      label={label}
      value={gap === null ? null : formatPercent(gap)}
      note={
        gap === null
          ? '상장한 지 13주가 안 됐어요'
          : `13주 평균보다 ${Math.abs(gap).toFixed(1)}% ${gap >= 0 ? '위' : '아래'}`
      }
    />
  )
}

export function InterestYoy({ series }: { readonly series: InterestSeries }) {
  const yoy = series.points.at(-1)?.yoy_percent ?? null
  return (
    <MetricCard
      label="관심도 52주 YoY"
      value={yoy === null ? null : formatPercent(yoy)}
      tone="interest"
      note={
        yoy === null
          ? '1년 전과 비교할 데이터가 없어요'
          : `최근 13주 평균이 1년 전보다 ${yoy >= 0 ? '높아요' : '낮아요'}`
      }
    />
  )
}

export function InterestNow({ series }: { readonly series: InterestSeries }) {
  const last = series.points.at(-1)
  return (
    <MetricCard
      label="지난주 관심도"
      value={last ? formatInterest(last.value) : null}
      note="5년 중 가장 높았던 때가 100"
    />
  )
}
