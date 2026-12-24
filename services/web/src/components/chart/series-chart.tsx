'use client'
import { useEffect, useMemo, useRef } from 'react'
import { useTheme } from 'next-themes'
import { LineChart } from 'echarts/charts'
import {
  DataZoomComponent,
  GridComponent,
  MarkPointComponent,
  TitleComponent,
  TooltipComponent,
} from 'echarts/components'
import { init, use as register, type ECharts } from 'echarts/core'
import { SVGRenderer } from 'echarts/renderers'
import { formatInterest, formatPrice } from '@/lib/format'
import { useMedia } from '@/lib/use-media'
import {
  chartHeight,
  chartOption,
  comparable,
  panels,
  type Palette,
} from './option'
import {
  periodLabel,
  pointAt,
  type ChartLayout,
  type ChartLine,
  type DateRange,
} from './model'

register([
  LineChart,
  GridComponent,
  TooltipComponent,
  DataZoomComponent,
  MarkPointComponent,
  TitleComponent,
  SVGRenderer,
])

const COLORS = {
  price: '--chart-price',
  interest: '--chart-interest',
  'keyword-2': '--chart-keyword-2',
  'keyword-3': '--chart-keyword-3',
  surface: '--card',
  border: '--border',
  grid: '--chart-grid',
  text: '--foreground',
  muted: '--text-tertiary',
  pointer: '--border-strong',
  filler: '--brand-subtle',
} as const

export function readPalette(
  element: HTMLElement = document.documentElement
): Palette {
  // SVG의 색과 글꼴에는 CSS 변수를 넣을 수 없어 실제 값을 읽는다.
  const style = getComputedStyle(element)
  const palette = Object.fromEntries(
    Object.entries(COLORS).map(([name, variable]) => [
      name,
      style.getPropertyValue(variable).trim(),
    ])
  )
  return {
    ...palette,
    filler: `${palette.interest}26`,
    font: getComputedStyle(document.body).fontFamily,
  }
}

const NARROW = '(max-width: 767px)'
const REDUCED = '(prefers-reduced-motion: reduce)'

const isoDate = (value: number) => new Date(value).toISOString().slice(0, 10)

/** 툴팁. 사용자가 적은 키워드가 들어가므로 HTML 문자열을 만들지 않는다. */
function tooltip(
  lines: readonly ChartLine[],
  original: readonly ChartLine[],
  date: string,
  palette: Palette
): HTMLElement | string {
  const rows = lines.flatMap((line, index) => {
    const point = pointAt(line, date)
    return point
      ? [{ line, point, source: pointAt(original[index], date) }]
      : []
  })
  if (rows.length === 0) return ''
  const root = document.createElement('div')
  const add = (parent: HTMLElement, text: string, css: string) => {
    const element = document.createElement('div')
    element.textContent = text
    element.style.cssText = css
    parent.append(element)
    return element
  }
  const first = rows.find(row => !row.line.step) ?? rows[0]
  add(
    root,
    periodLabel(first.point),
    `color:${palette.muted};margin-bottom:6px`
  )
  for (const { line, point, source } of rows) {
    const row = add(
      root,
      '',
      'display:flex;align-items:center;gap:8px;line-height:20px'
    )
    add(
      row,
      '',
      `width:10px;border-top:3px ${line.style} ${palette[line.color]}`
    )
    add(row, line.name, `color:${palette.muted}`)
    const price = source ?? point
    const rebased = line.kind === 'price' && lines !== original
    const value =
      line.kind === 'interest'
        ? formatInterest(point.value)
        : rebased
          ? point.value.toFixed(1)
          : formatPrice(price.value, line.currency)
    add(row, value, 'font-weight:600')
    const notes = [
      rebased ? formatPrice(price.value, line.currency) : null,
      point.traded !== undefined
        ? `실제 거래가 ${formatPrice(point.traded, line.currency)}`
        : null,
      line.step && point.start !== point.end
        ? `${short(point.start)}~${short(point.end)} 주 전체 값`
        : null,
    ].filter(note => note !== null)
    if (notes.length) add(row, notes.join(' · '), `color:${palette.muted}`)
  }
  if (lines !== original)
    add(root, '기간 첫날 = 100', `color:${palette.muted};margin-top:4px`)
  return root
}

const short = (date: string) => {
  const [, month, day] = date.split('-').map(Number)
  return `${month}/${day}`
}

export function SeriesChart({
  lines,
  layout,
  range,
  bounds,
  highlighted,
  onRangeChange,
  label,
}: {
  readonly lines: readonly ChartLine[]
  readonly layout: ChartLayout
  readonly range: DateRange
  readonly bounds: DateRange
  /** 범례에서 고른 선. 나머지는 흐려진다. */
  readonly highlighted?: string
  readonly onRangeChange?: (range: DateRange) => void
  readonly label: string
}) {
  const element = useRef<HTMLDivElement>(null)
  const chart = useRef<ECharts>(null)
  const { resolvedTheme } = useTheme()
  const narrow = useMedia(NARROW)
  const reduced = useMedia(REDUCED)

  const count = panels(lines, layout).length
  const plot = layout === 'list' ? 120 : count > 1 ? 150 : narrow ? 220 : 280
  const height = chartHeight(count, plot, layout, true)

  const listener = useRef(onRangeChange)
  useEffect(() => {
    listener.current = onRangeChange
  }, [onRangeChange])

  useEffect(() => {
    if (!element.current) return
    const instance = init(element.current, undefined, { renderer: 'svg' })
    chart.current = instance
    const observer = new ResizeObserver(() => instance.resize())
    observer.observe(element.current)
    let timer: ReturnType<typeof setTimeout>
    instance.on('datazoom', () => {
      clearTimeout(timer)
      timer = setTimeout(() => {
        const [zoom] = (
          instance.getOption() as {
            dataZoom: { startValue: number; endValue: number }[]
          }
        ).dataZoom
        listener.current?.({
          from: isoDate(zoom.startValue),
          to: isoDate(zoom.endValue),
        })
      }, 250)
    })
    return () => {
      clearTimeout(timer)
      observer.disconnect()
      instance.dispose()
      chart.current = null
    }
  }, [])

  const shown = useMemo(() => comparable(lines, range), [lines, range])
  useEffect(() => {
    // 테마가 바뀌면 CSS 변수의 값이 달라지므로 다시 읽는다.
    void resolvedTheme
    const palette = readPalette()
    const option = chartOption({
      lines,
      layout,
      range,
      bounds,
      palette,
      plot,
      minimap: true,
      animate: !reduced,
      highlighted,
      compact: narrow,
    })
    chart.current?.setOption(
      {
        ...option,
        tooltip: {
          ...(option.tooltip as object),
          formatter: (items: { axisValue: number }[]) =>
            items.length
              ? tooltip(shown, lines, isoDate(items[0].axisValue), palette)
              : '',
        },
      },
      { replaceMerge: ['series', 'grid', 'xAxis', 'yAxis', 'title'] }
    )
  }, [
    lines,
    shown,
    layout,
    range,
    bounds,
    plot,
    narrow,
    reduced,
    resolvedTheme,
    highlighted,
  ])

  return (
    <div
      ref={element}
      role="img"
      aria-label={label}
      style={{ height, touchAction: 'pan-y' }}
      className="w-full"
    />
  )
}
