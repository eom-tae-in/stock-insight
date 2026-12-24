import { expect, it } from 'vitest'
import {
  dateError,
  maskDate,
  monthsBefore,
  parseDate,
  rangeError,
  today,
} from './period'

const END = '2026-12-24'

it('숫자를 치는 동안 점을 넣는다', () => {
  expect(maskDate('2025')).toBe('2025')
  expect(maskDate('20250')).toBe('2025.0')
  expect(maskDate('2025.03.01x9')).toBe('2025.03.01')
})

it.each([
  ['2025030', '20250301처럼 8자리로 입력해 주세요'],
  ['20250230', '없는 날짜예요'],
  ['20261225', '최근 5년 안에서 골라 주세요'],
  ['20211223', '최근 5년 안에서 골라 주세요'],
  ['20211224', null],
  ['2026.12.24', null],
])('%s', (input, error) => {
  expect(dateError(input, END)).toBe(error)
})

it('시작과 끝을 함께 본다', () => {
  expect(rangeError('2026-02-01', '2026-01-01')).toBe(
    '시작일이 종료일보다 앞서야 해요'
  )
  expect(rangeError('2026-01-01', '2026-01-07')).toBe(
    '1주 이상으로 골라 주세요'
  )
  expect(rangeError('2026-01-01', '2026-01-08')).toBeNull()
})

it('달의 길이가 달라도 그 달 안의 날짜다', () => {
  expect(monthsBefore('2026-05-31', 3)).toBe('2026-02-28')
  expect(monthsBefore('2028-02-29', 60)).toBe('2023-02-28')
  expect(parseDate('20240229')).toBe('2024-02-29')
})

it('오늘은 한국 날짜다', () => {
  expect(today(new Date('2026-12-23T15:00:00Z'))).toBe('2026-12-24')
})
