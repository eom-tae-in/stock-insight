'use client'
import { useId, useMemo, useState, type PointerEvent } from 'react'
import { formatInterest, formatPrice, longDate } from '@/lib/format'
import type { InterestSeries, PriceSeries } from '@/lib/types'

const WIDTH = 334
const HEIGHT = 96
const PAD = 4
const GAP = 8

type Box = { readonly top: number; readonly bottom: number }
type Point = readonly [time: number, value: number]

const timeOf = (date: string) => Date.parse(date)

function lineScale(points: readonly Point[], box: Box) {
  const values = points.map(([, value]) => value)
  const min = Math.min(...values)
  const range = Math.max(...values) - min
  return (value: number) =>
    range === 0
      ? (box.top + box.bottom) / 2
      : box.bottom - ((value - min) / range) * (box.bottom - box.top)
}

function pathOf(
  points: readonly Point[],
  x: (time: number) => number,
  y: (value: number) => number,
  step: boolean
) {
  return points
    .map(([time, value], index) => {
      const to = `${x(time).toFixed(1)} ${y(value).toFixed(1)}`
      if (index === 0) return `M${to}`
      return step ? `H${x(time).toFixed(1)}V${y(value).toFixed(1)}` : `L${to}`
    })
    .join('')
}

function nearest(points: readonly Point[], time: number): Point | undefined {
  let best: Point | undefined
  for (const point of points)
    if (!best || Math.abs(point[0] - time) < Math.abs(best[0] - time))
      best = point
  return best
}

/** 카드에 넣는 작은 차트. 한 화면에 많이 나오므로 차트 라이브러리를 쓰지 않는다. */
export function MiniChart({
  price,
  interest,
  mode,
  label,
}: {
  readonly price?: PriceSeries
  readonly interest?: InterestSeries
  readonly mode: 'overlay' | 'split'
  readonly label: string
}) {
  const clip = useId()
  const [hover, setHover] = useState<number | null>(null)
  const view = useMemo(() => {
    const prices: Point[] = (price?.points ?? []).map(point => [
      timeOf(point.date),
      point.close,
    ])
    const interests: Point[] = (interest?.points ?? []).map(point => [
      timeOf(point.date),
      point.value,
    ])
    const times = [...prices, ...interests].map(([time]) => time)
    const start = Math.min(...times)
    const span = Math.max(...times) - start || 1
    const both = prices.length > 0 && interests.length > 0
    const middle = HEIGHT / 2
    const split = mode === 'split' && both
    const top: Box = {
      top: PAD,
      bottom: split ? middle - GAP / 2 : HEIGHT - PAD,
    }
    const bottom: Box = {
      top: split ? middle + GAP / 2 : PAD,
      bottom: HEIGHT - PAD,
    }
    const x = (time: number) => ((time - start) / span) * WIDTH
    const priceY = lineScale(prices, bottom)
    const interestY = lineScale(interests, top)
    return {
      prices,
      interests,
      start,
      span,
      x,
      priceY,
      interestY,
      pricePath: pathOf(prices, x, priceY, false),
      interestPath: pathOf(
        interests,
        x,
        interestY,
        interest?.provider === 'GOOGLE'
      ),
    }
  }, [price, interest, mode])

  const onPointerMove = (event: PointerEvent<HTMLDivElement>) => {
    const box = event.currentTarget.getBoundingClientRect()
    const ratio = Math.min(
      1,
      Math.max(0, (event.clientX - box.left) / box.width)
    )
    setHover(view.start + ratio * view.span)
  }
  const anchor =
    hover === null
      ? undefined
      : nearest(view.prices.length ? view.prices : view.interests, hover)
  const pricePoint = anchor && view.prices.find(([time]) => time === anchor[0])
  const interestPoint =
    anchor && view.interests.find(([time]) => time === anchor[0])
  const left = anchor ? (view.x(anchor[0]) / WIDTH) * 100 : 0

  return (
    <div
      className="relative h-24"
      onPointerMove={onPointerMove}
      onPointerLeave={() => setHover(null)}
    >
      <svg
        role="img"
        aria-label={label}
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        preserveAspectRatio="none"
        className="size-full"
      >
        <defs>
          <clipPath id={clip}>
            <rect width={WIDTH} height={HEIGHT} />
          </clipPath>
        </defs>
        <g
          clipPath={`url(#${clip})`}
          fill="none"
          strokeLinejoin="round"
          strokeLinecap="round"
        >
          <path
            d={view.interestPath}
            className="stroke-chart-interest"
            strokeWidth={1.75}
            vectorEffect="non-scaling-stroke"
          />
          {/* 배경색 테두리를 둘러 관심도 선 위에서도 주가가 묻히지 않게 한다. */}
          <path
            d={view.pricePath}
            className="stroke-card"
            strokeWidth={5}
            vectorEffect="non-scaling-stroke"
          />
          <path
            d={view.pricePath}
            className="stroke-chart-price"
            strokeWidth={1.75}
            vectorEffect="non-scaling-stroke"
          />
        </g>
      </svg>
      {anchor && (
        <>
          <span
            aria-hidden
            className="border-border-strong pointer-events-none absolute inset-y-0 border-l border-dashed"
            style={{ left: `${left}%` }}
          />
          <div
            className="bg-popover shadow-popover pointer-events-none absolute top-1 z-10 rounded-md border px-2.5 py-1.5 text-xs leading-[18px] whitespace-nowrap"
            style={
              left > 50
                ? { right: `calc(${100 - left}% + 8px)` }
                : { left: `calc(${left}% + 8px)` }
            }
          >
            <p className="text-text-secondary">
              {longDate(new Date(anchor[0]).toISOString().slice(0, 10))} 주
            </p>
            <p className="font-semibold">
              {[
                pricePoint &&
                  formatPrice(pricePoint[1], price?.currency ?? null),
                interestPoint && `관심도 ${formatInterest(interestPoint[1])}`,
              ]
                .filter(Boolean)
                .join(' · ')}
            </p>
          </div>
        </>
      )}
    </div>
  )
}
