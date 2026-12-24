import type { Card, PriceSeries, Provider, Stock } from './types'

type Currency = PriceSeries['currency']

const won = new Intl.NumberFormat('ko-KR', { maximumFractionDigits: 0 })
const dollar = new Intl.NumberFormat('en-US', {
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

export function formatPrice(value: number, currency: Currency): string {
  if (currency === 'KRW') return `₩${won.format(value)}`
  if (currency === 'USD') return `$${dollar.format(value)}`
  return dollar.format(value)
}

/** 좁은 화면의 축. 10만처럼 줄여 쓴다. */
export function formatAxisPrice(value: number, currency: Currency): string {
  if (currency !== 'KRW' || value < 10_000)
    return currency === 'USD' && value >= 10
      ? `$${Math.round(value)}`
      : formatPrice(value, currency)
  return `${Math.round(value / 1_000) / 10}만`
}

export function formatPercent(value: number, digits = 1): string {
  const rounded = Number(value.toFixed(digits))
  return `${rounded > 0 ? '+' : ''}${rounded.toFixed(digits)}%`
}

export const formatInterest = (value: number) =>
  String(Math.round(value * 10) / 10)

/** 2026-12-22 → 12.22 */
export const shortDate = (date: string) => date.slice(5).replace('-', '.')

/** 2026-12-22 → 2026.12.22 */
export const longDate = (date: string) => date.replaceAll('-', '.')

const koreanParts = (time: string) =>
  Object.fromEntries(
    new Intl.DateTimeFormat('en-CA', {
      timeZone: 'Asia/Seoul',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    })
      .formatToParts(new Date(time))
      .map(({ type, value }) => [type, value])
  )

/** 시각을 한국 날짜로. 2026.12.24 */
export function koreanDate(time: string): string {
  const { year, month, day } = koreanParts(time)
  return `${year}.${month}.${day}`
}

/** 시각을 한국 시각으로. 12.24 18:30 */
export function koreanTime(time: string): string {
  const { month, day, hour, minute } = koreanParts(time)
  return `${month}.${day} ${hour}:${minute}`
}

const MARKET_NAMES: Readonly<Record<Stock['market'], string>> = {
  KOSPI: '코스피',
  KOSDAQ: '코스닥',
  NYSE: 'NYSE',
  NASDAQ: '나스닥',
  AMEX: 'AMEX',
  NYSE_ARCA: 'NYSE Arca',
  CBOE: 'Cboe',
  IEX: 'IEX',
  TXSE: 'TXSE',
  OTHER: '미국',
}
export const marketName = (market: Stock['market']) => MARKET_NAMES[market]

export const providerName = (provider: Provider) =>
  provider === 'NAVER' ? '네이버' : 'Google'

const DEVICES = { all: '전체', pc: 'PC', mo: '모바일' } as const
const GENDERS = { all: '전체', m: '남성', f: '여성' } as const
export const AGES = {
  '1': '0~12세',
  '2': '13~18세',
  '3': '19~24세',
  '4': '25~29세',
  '5': '30~34세',
  '6': '35~39세',
  '7': '40~44세',
  '8': '45~49세',
  '9': '50~54세',
  '10': '55~59세',
  '11': '60세 이상',
} as const
export const GEOS = {
  WW: '전 세계',
  US: '미국',
  CA: '캐나다',
  GB: '영국',
  DE: '독일',
  FR: '프랑스',
  IT: '이탈리아',
  JP: '일본',
  KR: '한국',
} as const
export { DEVICES, GENDERS }

/** 관심도를 모은 조건. 네이버에서 아무것도 고르지 않았으면 "전체". */
export function describeConditions(conditions: {
  readonly device?: keyof typeof DEVICES
  readonly gender?: keyof typeof GENDERS
  readonly ages?: readonly (keyof typeof AGES)[]
  readonly geo?: keyof typeof GEOS
}): string {
  if (conditions.geo) return GEOS[conditions.geo]
  const parts = [
    conditions.device && conditions.device !== 'all'
      ? DEVICES[conditions.device]
      : null,
    conditions.gender && conditions.gender !== 'all'
      ? GENDERS[conditions.gender]
      : null,
    conditions.ages?.length
      ? conditions.ages.map(age => AGES[age]).join(', ')
      : null,
  ].filter(part => part !== null)
  return parts.length ? parts.join(' · ') : '전체'
}

/** 기본값에서 바꾼 조건. 바꾼 것이 없으면 빈 글자다. */
export function chosenConditions(
  conditions: Parameters<typeof describeConditions>[0] = {}
): string {
  const text = describeConditions(conditions)
  return text === '전체' || conditions.geo === 'WW' ? '' : text
}

/**
 * 차트에 적는 키워드의 이름. 성별이나 연령, 지역을 골랐으면 함께 적는다.
 * 같은 말이 둘이면 어디서 온 것인지도 적어 구분한다.
 */
export function interestName(
  name: string,
  provider: Provider,
  conditions: Parameters<typeof describeConditions>[0] = {},
  twice = false
): string {
  if (twice)
    return `${name} (${providerName(provider)} · ${describeConditions(conditions)})`
  const chosen = chosenConditions(conditions)
  return chosen ? `${name} (${chosen})` : name
}

/** 카드의 주인공과 상대. 내 종목은 종목이, 내 키워드는 키워드가 주인공이다. */
export function cardNames(card: Card) {
  const stock = card.stock?.name
  const keyword = card.keyword?.label
  return card.collection === 'STOCKS'
    ? { title: stock ?? '', counterpart: keyword }
    : { title: keyword ?? '', counterpart: stock }
}
