import type { SheetData } from 'write-excel-file/browser'
import { priceLine, within, type DateRange } from '@/components/chart/model'
import { longDate, shortDate } from '@/lib/format'
import { seriesKind } from '@/lib/series'
import type { PriceSeries } from '@/lib/types'

/** 국내 주가만 넣는다. 관심도와 해외 주가는 공급원이 재배포를 막는다(ADR-0022). */
export const canExport = (key: string) => seriesKind(key) === 'KR'

const AVERAGES = {
  day: '7일 평균',
  week: '13주 평균',
  month: '3개월 평균',
} as const

const bold = (value: string) => ({ value, fontWeight: 'bold' as const })

export function sheetRows(series: PriceSeries, range: DateRange): SheetData {
  // 일 단위에는 전년 대비와 괴리가 없다.
  const compared = series.interval !== 'day'
  // 차트에 보이는 것과 같은 점만 담는다.
  const line = priceLine(series, { color: 'price', style: 'solid' })
  const shown = new Set(within(line, range).map(point => point.date))
  const points = series.points.filter(point => shown.has(point.date))
  return [
    [
      '날짜',
      '시가',
      '고가',
      '저가',
      '종가',
      '거래량',
      AVERAGES[series.interval],
      ...(compared ? ['평균과의 차이(%)', '전년 대비(%)'] : []),
    ].map(bold),
    ...points.map(point => [
      point.date,
      point.open,
      point.high,
      point.low,
      point.close,
      point.volume,
      point.average,
      ...(compared ? [point.gap_percent, point.yoy_percent] : []),
    ]),
    [],
    [
      `출처: 금융위원회 주식시세정보${series.range.end ? `, ${shortDate(series.range.end)}까지` : ''}. 가격은 분할을 반영했습니다. 지난 기간의 기록이며 예측이 아닙니다.`,
    ],
  ]
}

/** 엑셀이 시트 이름에 허락하지 않는 글자를 뺀다. */
function sheetName(name: string, used: Set<string>): string {
  const base = name.replace(/[[\]:*?/\\]/g, ' ').slice(0, 28)
  let result = base
  for (let count = 2; used.has(result); count += 1) result = `${base} ${count}`
  used.add(result)
  return result
}

export async function saveExcel(
  series: readonly PriceSeries[],
  range: DateRange
) {
  const { default: writeExcelFile } = await import('write-excel-file/browser')
  const used = new Set<string>()
  await writeExcelFile(
    series.map(item => ({
      sheet: sheetName(item.name, used),
      data: sheetRows(item, range),
      columns: Array.from({ length: 9 }, () => ({ width: 14 })),
    }))
  ).toFile(
    `${series[0].name} ${longDate(range.from)}-${longDate(range.to)}.xlsx`
  )
}
