import type { EChartsCoreOption } from 'echarts/core'
import { formatAxisPrice, formatPrice } from '@/lib/format'
import {
  rebase,
  splitMissing,
  within,
  type ChartLayout,
  type ChartLine,
  type DateRange,
} from './model'

export type Palette = Readonly<Record<string, string>>

type Panel = { readonly lines: readonly ChartLine[] }

const DASH = { solid: 'solid', dashed: [8, 5], dotted: [2, 4] } as const
const GAP = 28
const AXIS = 28
const MINIMAP = 36
/** 일 보기에서 이보다 길면 하루하루 값은 흐리게, 7일 평균은 진하게 그린다. */
const LONG_RANGE_DAYS = 3 * 365

const isLong = (range: DateRange) =>
  (Date.parse(range.to) - Date.parse(range.from)) / 86_400_000 >=
  LONG_RANGE_DAYS

export const showsAverage = (line: ChartLine, range: DateRange) =>
  line.daily &&
  isLong(range) &&
  line.points.some(point => point.average !== null)

/** 기준은 위 칸, 붙인 것은 아래 칸. 나열은 하나씩 한 칸이다. */
export function panels(
  lines: readonly ChartLine[],
  layout: ChartLayout
): Panel[] {
  if (layout === 'list') return lines.map(line => ({ lines: [line] }))
  if (layout === 'split' && lines.length > 1)
    return [{ lines: lines.slice(0, 1) }, { lines: lines.slice(1) }]
  return [{ lines }]
}

/** 나열해서 볼 때 칸마다 이름을 적을 자리 */
const TITLE = 14
const gridTop = (index: number, plot: number) =>
  12 + TITLE + index * (plot + GAP)

export function chartHeight(
  count: number,
  plot: number,
  layout: ChartLayout,
  minimap: boolean
) {
  return (
    12 +
    (layout === 'list' ? TITLE : 0) +
    count * plot +
    (count - 1) * GAP +
    AXIS +
    (minimap ? MINIMAP + 8 : 0)
  )
}

/** 종목이 둘 이상이면 모두 기간 첫날 = 100으로 바꾼다. */
export function comparable(
  lines: readonly ChartLine[],
  range: DateRange
): readonly ChartLine[] {
  const stocks = lines.filter(line => line.kind === 'price').length
  return stocks < 2
    ? lines
    : lines.map(line => (line.kind === 'price' ? rebase(line, range) : line))
}

function priceBounds(lines: readonly ChartLine[], range: DateRange) {
  const values = lines.flatMap(line =>
    within(line, range).map(point => point.value)
  )
  if (values.length === 0) return {}
  const min = Math.min(...values)
  const max = Math.max(...values)
  const room = (max - min || max || 1) * 0.08
  return { min: Math.max(0, min - room), max: max + room }
}

export function chartOption({
  lines: raw,
  layout,
  range,
  bounds,
  palette,
  plot,
  minimap,
  animate,
  highlighted,
  compact = false,
}: {
  readonly lines: readonly ChartLine[]
  readonly layout: ChartLayout
  readonly range: DateRange
  /** 끌어서 볼 수 있는 전체 범위 */
  readonly bounds: DateRange
  readonly palette: Palette
  readonly plot: number
  readonly minimap: boolean
  readonly animate: boolean
  /** 이 선만 진하게, 나머지는 흐리게 */
  readonly highlighted?: string
  /** 좁은 화면. 주가 눈금을 짧게 적는다. */
  readonly compact?: boolean
}): EChartsCoreOption {
  const lines = comparable(raw, range)
  const rebased = lines !== raw
  const groups = panels(lines, layout)
  const long = isLong(range)
  // 쓰지 않는 축의 자리는 비워 두지 않는다.
  const left = lines.some(line => line.kind === 'interest')
    ? compact
      ? 32
      : 44
    : 8
  const right = lines.some(line => line.kind === 'price')
    ? compact
      ? 48
      : 72
    : 8

  const grid: object[] = []
  const xAxis: object[] = []
  const yAxis: object[] = []
  const series: object[] = []
  const title: object[] = []

  groups.forEach((group, index) => {
    const last = index === groups.length - 1
    const prices = group.lines.filter(line => line.kind === 'price')
    const hasInterest = group.lines.some(line => line.kind === 'interest')
    if (layout === 'list')
      title.push({
        text: group.lines[0].name,
        left: left - 5,
        top: gridTop(index, plot) - 26,
        textStyle: {
          color: palette.text,
          fontFamily: palette.font,
          fontSize: 12,
          fontWeight: 600,
        },
      })
    grid.push({
      left,
      right,
      top: gridTop(index, plot) - (layout === 'list' ? 0 : TITLE),
      height: plot,
    })
    xAxis.push({
      type: 'time',
      gridIndex: index,
      min: bounds.from,
      max: bounds.to,
      axisLine: { lineStyle: { color: palette.border } },
      axisTick: { show: false },
      splitLine: { show: false },
      axisLabel: {
        show: last,
        color: palette.muted,
        fontSize: 12,
        hideOverlap: true,
        formatter: { year: '{yyyy}', month: '{yyyy}.{MM}', day: '{MM}.{dd}' },
      },
      axisPointer: { label: { show: false } },
    })
    // 왼쪽은 늘 관심도, 오른쪽은 늘 주가다. 가로 보조선은 주가 눈금에만 긋는다.
    yAxis.push(
      {
        type: 'value',
        gridIndex: index,
        position: 'left',
        show: hasInterest,
        min: 0,
        max: 100,
        interval: 50,
        axisLabel: { color: palette.muted, fontSize: 12 },
        splitLine: {
          show: prices.length === 0,
          lineStyle: { color: palette.grid },
        },
      },
      {
        type: 'value',
        gridIndex: index,
        position: 'right',
        show: prices.length > 0,
        ...priceBounds(prices, range),
        splitNumber: plot > 200 ? 4 : 3,
        axisLabel: {
          color: palette.muted,
          showMinLabel: false,
          showMaxLabel: false,
          formatter: (value: number) =>
            rebased
              ? String(Math.round(value))
              : (compact ? formatAxisPrice : formatPrice)(
                  value,
                  prices[0]?.currency ?? null
                ),
        },
        splitLine: {
          showMinLine: false,
          showMaxLine: false,
          lineStyle: { color: palette.grid },
        },
      }
    )

    // 관심도를 먼저, 주가를 나중에 그려 주가가 위에 오게 한다.
    const ordered = [...group.lines].sort(
      (a, b) => Number(a.kind === 'price') - Number(b.kind === 'price')
    )
    for (const line of ordered) {
      const color = palette[line.color] ?? palette.price
      const bold = long && showsAverage(line, range)
      const { solid, bridges } = splitMissing(line.points, line.missing)
      const final = line.points.at(-1)
      if (line.step && final) solid.push([final.end, final.value])
      const base = {
        type: 'line',
        xAxisIndex: index,
        yAxisIndex: index * 2 + (line.kind === 'price' ? 1 : 0),
        showSymbol: false,
        connectNulls: false,
        sampling: line.step ? undefined : 'lttb',
        step: line.step ? 'end' : undefined,
        name: line.key,
        animation: animate,
      }
      const width = 2
      const dim = highlighted && highlighted !== line.key ? 0.2 : 1
      if (line.kind === 'price')
        series.push({
          ...base,
          id: `${line.key}/halo`,
          data: solid,
          silent: true,
          z: 3,
          lineStyle: { color: palette.surface, width: width + 4, opacity: dim },
          emphasis: { disabled: true },
        })
      series.push({
        ...base,
        id: line.key,
        data: solid,
        z: line.kind === 'price' ? 4 : 2,
        itemStyle: { color },
        lineStyle: {
          color,
          width: bold ? 1 : width,
          opacity: bold ? 0.35 * dim : dim,
          type: DASH[line.style],
        },
        emphasis: { focus: 'none', lineStyle: { width } },
        markPoint: marks(line, palette),
      })
      if (bold)
        series.push({
          ...base,
          id: `${line.key}/average`,
          data: splitMissing(line.points, line.missing, p => p.average).solid,
          z: 5,
          silent: true,
          lineStyle: {
            color,
            width: 2.5,
            opacity: dim,
            type: DASH[line.style],
          },
        })
      bridges.forEach((points, bridge) =>
        series.push({
          ...base,
          id: `${line.key}/missing/${bridge}`,
          data: points,
          step: undefined,
          sampling: undefined,
          silent: true,
          z: 2,
          lineStyle: { color, width: 1.5, type: [2, 4], opacity: 0.6 * dim },
          markPoint: {
            silent: true,
            symbol: 'circle',
            symbolSize: 1,
            itemStyle: { color: 'transparent' },
            label: {
              formatter: '데이터 없음',
              position: 'top',
              color: palette.muted,
              fontSize: 11,
            },
            data: [{ coord: [points[0][0], points[0][1]] }],
          },
        })
      )
    }
  })

  const axes = groups.map((_, index) => index)
  const zoom = {
    xAxisIndex: axes,
    startValue: range.from,
    endValue: range.to,
    filterMode: 'none',
    minValueSpan: 7 * 86_400_000,
  }
  return {
    animationDuration: 200,
    animationDurationUpdate: 300,
    textStyle: { fontFamily: palette.font },
    title,
    grid,
    xAxis,
    yAxis,
    series,
    axisPointer: { link: [{ xAxisIndex: 'all' }] },
    tooltip: {
      trigger: 'axis',
      confine: true,
      backgroundColor: palette.surface,
      borderColor: palette.border,
      padding: 12,
      textStyle: {
        color: palette.text,
        fontFamily: palette.font,
        fontSize: 12,
      },
      axisPointer: {
        type: 'line',
        lineStyle: { color: palette.pointer, type: 'dashed' },
      },
    },
    dataZoom: [
      {
        type: 'inside',
        zoomOnMouseWheel: true,
        moveOnMouseMove: true,
        preventDefaultMouseMove: false,
        ...zoom,
      },
      ...(minimap
        ? [
            {
              type: 'slider',
              ...zoom,
              left,
              right,
              bottom: 4,
              height: MINIMAP,
              showDetail: false,
              brushSelect: false,
              borderColor: palette.border,
              fillerColor: palette.filler,
              handleStyle: {
                color: palette.interest,
                borderColor: palette.interest,
              },
              moveHandleSize: 0,
              dataBackground: {
                lineStyle: { color: palette.pointer, width: 1 },
                areaStyle: { opacity: 0 },
              },
              selectedDataBackground: {
                lineStyle: { color: palette.interest, width: 1 },
                areaStyle: { opacity: 0 },
              },
            },
          ]
        : []),
    ],
  }
}

function marks(line: ChartLine, palette: Palette) {
  const data = line.splits.flatMap(split => {
    const point = line.points.findLast(p => p.date <= split.date)
    return point
      ? [{ coord: [point.date, point.value], value: split.label }]
      : []
  })
  if (data.length === 0) return undefined
  return {
    silent: true,
    symbol: 'circle',
    symbolSize: 7,
    itemStyle: { color: palette[line.color] },
    label: {
      formatter: '{c}',
      position: 'top',
      color: palette.text,
      fontSize: 11,
      backgroundColor: palette.surface,
      padding: 2,
    },
    data,
  }
}
