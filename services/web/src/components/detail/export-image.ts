import { init, use as register } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import {
  chartHeight,
  chartOption,
  panels,
  type Palette,
} from '@/components/chart/option'
import type {
  ChartLayout,
  ChartLine,
  DateRange,
} from '@/components/chart/model'
import { readPalette } from '@/components/chart/series-chart'
import { longDate } from '@/lib/format'
import type { RelationView } from '@/lib/relation'
import type { Interval } from '@/lib/types'

register([CanvasRenderer])

const WIDTH = 960
const PAD = 40
const SCALE = 2
const UNITS = { day: '일', week: '주', month: '월' } as const
const ARROWS = { SAME: '↗', OPPOSITE: '↘', NONE: '−', UNKNOWN: '−' } as const
const DASH = { solid: [], dashed: [8, 5], dotted: [2, 4] } as const

export type ImageContent = {
  readonly lines: readonly ChartLine[]
  readonly layout: ChartLayout
  readonly range: DateRange
  readonly interval: Interval
  /** 카드의 쌍만 보고 있을 때의 관계 문장 */
  readonly relation: RelationView | null
  readonly source: string
}

export const imageTitle = ([base, ...others]: readonly ChartLine[]) =>
  others.length
    ? `${base.name} × ${others.map(line => line.name).join(', ')}`
    : base.name

/** 어두운 화면에서 저장해도 밝은 배경으로 만든다. */
function lightPalette(): Palette & { readonly brand: string } {
  const element = document.createElement('div')
  element.className = 'light'
  document.body.append(element)
  const palette = readPalette(element)
  const style = getComputedStyle(element)
  const value = (name: string) => style.getPropertyValue(name).trim()
  const result = {
    ...palette,
    brand: value('--brand-text'),
    opposite: value('--relation-opposite'),
  }
  element.remove()
  return result
}

function drawChart(content: ImageContent, palette: Palette) {
  const count = panels(content.lines, content.layout).length
  const plot = content.layout === 'list' ? 110 : count > 1 ? 150 : 260
  const width = WIDTH - PAD * 2
  const height = chartHeight(count, plot, content.layout, false)
  const element = document.createElement('div')
  const chart = init(element, undefined, { renderer: 'canvas', width, height })
  chart.setOption({
    ...chartOption({
      ...content,
      bounds: content.range,
      palette,
      plot,
      minimap: false,
      animate: false,
    }),
    animation: false,
    tooltip: { show: false },
  })
  const canvas = chart.renderToCanvas({ pixelRatio: SCALE })
  chart.dispose()
  return { canvas, width, height }
}

/** 기간, 출처, "예측이 아니에요"를 함께 넣은 PNG(ADR-0022) */
export async function drawImage(content: ImageContent): Promise<Blob> {
  const palette = lightPalette()
  const font = (size: number, weight = 400) =>
    `${weight} ${size}px ${palette.font}`
  const title = imageTitle(content.lines)
  await Promise.all(
    [400, 600, 700].map(weight => document.fonts.load(font(16, weight), title))
  )
  const chart = drawChart(content, palette)
  const rebased = content.lines.filter(line => line.kind === 'price').length > 1

  const relationTop = 112
  const legendTop = content.relation ? relationTop + 36 : relationTop
  const hasLegend = content.lines.length > 1 && content.layout !== 'list'
  const chartTop = legendTop + (hasLegend ? 32 : 0)
  const footer = chartTop + chart.height + 28
  const canvas = document.createElement('canvas')
  canvas.width = WIDTH * SCALE
  canvas.height = (footer + PAD) * SCALE
  const context = canvas.getContext('2d')
  if (!context) throw new Error('그림을 그릴 수 없는 브라우저')
  context.scale(SCALE, SCALE)
  context.fillStyle = palette.surface
  context.fillRect(0, 0, WIDTH, footer + PAD)
  context.textBaseline = 'middle'

  const text = (
    value: string,
    x: number,
    y: number,
    style: {
      font: string
      color: string
      align?: CanvasTextAlign
      max?: number
    }
  ) => {
    context.font = style.font
    context.fillStyle = style.color
    context.textAlign = style.align ?? 'left'
    context.fillText(fit(context, value, style.max ?? Infinity), x, y)
    return context.measureText(value).width
  }
  const right = WIDTH - PAD

  text(title, PAD, 54, {
    font: font(24, 700),
    color: palette.text,
    max: WIDTH - PAD * 2 - 160,
  })
  text('StockInsight', right, 54, {
    font: font(16, 700),
    color: palette.brand,
    align: 'right',
  })
  text(
    [
      `${longDate(content.range.from)} ~ ${longDate(content.range.to)}`,
      `${UNITS[content.interval]} 단위`,
      ...(rebased ? ['주가는 기간 첫날 = 100'] : []),
    ].join(' · '),
    PAD,
    84,
    { font: font(14), color: palette.muted }
  )
  if (content.relation) {
    const { direction, text: sentence, label } = content.relation
    text(ARROWS[direction], PAD, relationTop + 8, {
      font: font(18, 600),
      color:
        direction === 'SAME'
          ? palette.interest
          : direction === 'OPPOSITE'
            ? palette.opposite
            : palette.muted,
    })
    text(sentence, PAD + 26, relationTop + 8, {
      font: font(16, 600),
      color: palette.text,
    })
    if (label)
      text(label, right, relationTop + 8, {
        font: font(14, 600),
        color: palette.text,
        align: 'right',
      })
  }
  if (hasLegend) {
    let x = PAD
    const room = (WIDTH - PAD * 2) / content.lines.length - 48
    for (const line of content.lines) {
      context.strokeStyle = palette[line.color]
      context.lineWidth = 3
      context.setLineDash([...DASH[line.style]])
      context.beginPath()
      context.moveTo(x, legendTop + 8)
      context.lineTo(x + 22, legendTop + 8)
      context.stroke()
      const width = text(line.name, x + 30, legendTop + 8, {
        font: font(13, 600),
        color: palette.text,
        max: room,
      })
      x += Math.min(width, room) + 48
    }
    context.setLineDash([])
  }
  context.drawImage(chart.canvas, PAD, chartTop, chart.width, chart.height)
  const note = '지난 기간의 기록이며 예측이 아니에요'
  text(note, PAD, footer, { font: font(12), color: palette.muted })
  // 출처는 오른쪽 아래에 작은 회색 한 줄로 넣는다.
  text(content.source, right, footer, {
    font: font(12),
    color: palette.muted,
    align: 'right',
    max: WIDTH - PAD * 2 - 240,
  })
  return new Promise((resolve, reject) =>
    canvas.toBlob(
      blob =>
        blob ? resolve(blob) : reject(new Error('이미지를 만들지 못했다')),
      'image/png'
    )
  )
}

function fit(context: CanvasRenderingContext2D, value: string, max: number) {
  if (context.measureText(value).width <= max) return value
  let short = [...value]
  while (
    short.length > 1 &&
    context.measureText(`${short.join('')}…`).width > max
  )
    short = short.slice(0, -1)
  return `${short.join('')}…`
}
