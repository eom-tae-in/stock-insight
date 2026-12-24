import { shortDate } from './format'
import { seriesKind } from './series'
import type { AnySeries } from './api/queries'

const SOURCES: Readonly<Record<string, string>> = {
  KR: '주가 금융위원회',
  US: '주가 Yahoo Finance',
  naver: '관심도 네이버 데이터랩',
  google: '관심도 Google Trends',
}

/** 차트 아래에 적는 출처와 데이터가 들어온 마지막 날짜 */
export function sourceText(series: readonly AnySeries[]): string {
  const lines = series.map(item => {
    const source = SOURCES[seriesKind(item.series_key)] ?? '지수'
    return item.range.end
      ? `${source} ${shortDate(item.range.end)}까지`
      : source
  })
  return [...new Set(lines)].join(' · ')
}
