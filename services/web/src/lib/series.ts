/** 시계열 키에서 읽어도 되는 것은 첫 `|` 앞의 종류뿐이다(약속서의 SeriesKey). */
export type SeriesKind = 'KR' | 'US' | 'INDEX' | 'naver' | 'google'

export const seriesKind = (key: string) => key.split('|', 1)[0] as SeriesKind

export function isInterestKey(key: string): boolean {
  const kind = seriesKind(key)
  return kind === 'naver' || kind === 'google'
}
