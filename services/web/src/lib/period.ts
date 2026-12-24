import type { DateRange } from '@/components/chart/model'

export const PERIODS = [
  { id: '3m', label: '3개월', months: 3 },
  { id: '6m', label: '6개월', months: 6 },
  { id: '1y', label: '1년', months: 12 },
  { id: '3y', label: '3년', months: 36 },
  { id: '5y', label: '5년', months: 60 },
] as const
export type PeriodId = (typeof PERIODS)[number]['id']
export type Period = PeriodId | DateRange

const iso = (date: Date) => date.toISOString().slice(0, 10)

/** 한국 날짜로 오늘 */
export const today = (now = new Date()) =>
  iso(new Date(now.getTime() + 9 * 3_600_000))

export function monthsBefore(date: string, months: number): string {
  const [year, month, day] = date.split('-').map(Number)
  const last = new Date(Date.UTC(year, month - months, 0)).getUTCDate()
  return iso(new Date(Date.UTC(year, month - 1 - months, Math.min(day, last))))
}

export type Bounds = DateRange

export const addDays = (date: string, days: number) =>
  iso(new Date(Date.parse(date) + days * 86_400_000))

export function periodRange(period: Period, end = today()): DateRange {
  if (typeof period === 'object') return period
  const { months } = PERIODS.find(item => item.id === period) ?? PERIODS[4]
  return { from: monthsBefore(end, months), to: end }
}

/** 숫자만 남기고 2025.03.01 모양으로 점을 넣는다. */
export function maskDate(input: string): string {
  const digits = input.replace(/\D/g, '').slice(0, 8)
  return [digits.slice(0, 4), digits.slice(4, 6), digits.slice(6)]
    .filter(Boolean)
    .join('.')
}

export function parseDate(input: string): string | null {
  const digits = input.replace(/\D/g, '')
  if (digits.length !== 8) return null
  const text = `${digits.slice(0, 4)}-${digits.slice(4, 6)}-${digits.slice(6)}`
  const date = new Date(`${text}T00:00:00Z`)
  return Number.isNaN(date.getTime()) || iso(date) !== text ? null : text
}

/** 화면 명세 6장의 오류 문구. 문제가 없으면 null. */
export function dateError(input: string, end = today()): string | null {
  if (input.replace(/\D/g, '').length !== 8)
    return '20250301처럼 8자리로 입력해 주세요'
  const date = parseDate(input)
  if (!date) return '없는 날짜예요'
  if (date > end || date < monthsBefore(end, 60))
    return '최근 5년 안에서 골라 주세요'
  return null
}

export function rangeError(from: string, to: string): string | null {
  if (from > to) return '시작일이 종료일보다 앞서야 해요'
  const days = (Date.parse(to) - Date.parse(from)) / 86_400_000
  return days < 7 ? '1주 이상으로 골라 주세요' : null
}
