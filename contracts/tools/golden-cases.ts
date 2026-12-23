/** 정답 데이터의 입력. 모두 지어낸 값이라 공급원 약관과 무관하고, 같은 씨앗이면 늘 같다. */
import {
  addDays,
  googleMetrics,
  naverMetrics,
  priceMetrics,
  round2,
  type DailyPrice,
} from './metrics'

function random(seed: number) {
  let state = seed
  return () => {
    state = (state + 0x6d2b79f5) | 0
    let t = Math.imul(state ^ (state >>> 15), 1 | state)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

function days(start: string, end: string, keep: (date: string) => boolean) {
  const result: string[] = []
  for (let date = start; date <= end; date = addDays(date, 1))
    if (keep(date)) result.push(date)
  return result
}
const isWeekday = (date: string) => ![0, 6].includes(new Date(date).getUTCDay())
const between = (start: string, end: string) => (date: string) =>
  date >= start && date <= end

function prices(dates: string[], seed: number, first: number, unit: number) {
  const next = random(seed)
  const snap = (value: number) => round2(Math.round(value / unit) * unit)
  let close = first
  return dates.map((date): DailyPrice => {
    const open = snap(close * (1 + (next() - 0.5) * 0.01))
    close = snap(open * (1 + (next() - 0.49) * 0.04))
    return {
      date,
      open,
      high: snap(Math.max(open, close) * (1 + next() * 0.01)),
      low: snap(Math.min(open, close) * (1 - next() * 0.01)),
      close,
      volume: 100_000 + Math.floor(next() * 900_000),
    }
  })
}

/** 주마다 하루만 거래하는 종목. 종가를 그대로 주 종가로 만들어 손으로 확인하기 쉽다 */
function weekly(closes: number[], start = '2024-01-05') {
  const dates = closes.map((_, index) => addDays(start, index * 7))
  return {
    trading_days: dates,
    prices: closes.map((close, index) => ({
      date: dates[index],
      open: close,
      high: close,
      low: close,
      close,
      volume: 1,
    })),
  }
}
const fill = (length: number, value: number) =>
  Array.from({ length }, () => value)

function priceCase(
  name: string,
  description: string,
  input: Parameters<typeof priceMetrics>[0]
) {
  return {
    path: `market-data/testdata/indicators/${name}.json`,
    content: { description, input, expected: priceMetrics(input) },
  }
}
function naverCase(
  name: string,
  description: string,
  input: Parameters<typeof naverMetrics>[0]
) {
  return {
    path: `trend-data/testdata/indicators/${name}.json`,
    content: {
      description,
      provider: 'NAVER',
      input,
      expected: naverMetrics(input),
    },
  }
}
function googleCase(
  name: string,
  description: string,
  input: Parameters<typeof googleMetrics>[0]
) {
  return {
    path: `trend-data/testdata/indicators/${name}.json`,
    content: {
      description,
      provider: 'GOOGLE',
      input,
      expected: googleMetrics(input),
    },
  }
}

function longPrice() {
  const holidays = new Set(
    [2020, 2021, 2022, 2023, 2024, 2025, 2026].flatMap(year => [
      `${year}-01-01`,
      `${year}-05-05`,
      `${year}-12-25`,
      `${year}-12-31`,
    ])
  )
  const longHoliday = between('2023-10-02', '2023-10-06')
  const trading_days = days(
    '2020-06-17',
    '2026-12-31',
    date => isWeekday(date) && !holidays.has(date) && !longHoliday(date)
  )
  return {
    trading_days,
    prices: prices(
      trading_days.filter(date => date <= '2026-12-22'),
      20261223,
      50_000,
      100
    ),
  }
}

function gappedPrice() {
  const trading_days = days('2024-01-01', '2026-01-30', isWeekday)
  const lostWeek = between('2024-09-09', '2024-09-13')
  const lostDays = new Set(['2024-06-05', '2024-11-29'])
  return {
    trading_days,
    prices: prices(trading_days, 7, 120, 0.01).filter(
      ({ date }) => !lostWeek(date) && !lostDays.has(date)
    ),
  }
}

function naverValues(start: string, end: string, seed: number) {
  const next = random(seed)
  const raw = days(start, end, () => true).map((date, index) => ({
    date,
    value:
      40 + 25 * Math.sin(index / 58) + (isWeekday(date) ? 8 : 0) + next() * 12,
  }))
  const peak = Math.max(...raw.map(({ value }) => value))
  return raw.map(({ date, value }) => ({
    date,
    value: Math.round((value / peak) * 100 * 1e5) / 1e5,
  }))
}

export function goldenCases() {
  const naverLong = naverValues('2021-12-22', '2026-12-21', 11)
  const naverGap = naverValues('2024-01-01', '2026-01-31', 12)
  const zeroStart = days('2024-01-01', '2025-06-29', () => true)
  const next = random(13)
  const googleWeeks = Array.from({ length: 262 }, (_, index) => ({
    start: addDays('2021-12-19', index * 7),
    value: Math.min(
      99,
      Math.round(45 + 25 * Math.sin(index / 9) + next() * 20)
    ),
  }))
  googleWeeks[100].value = 100

  return [
    priceCase(
      'long-history',
      '약 6.5년. 수요일에 상장했고, 일주일을 통째로 쉰 주(2023-10-02)가 있고, 마지막 주와 달은 끝나지 않았다',
      longPrice()
    ),
    priceCase(
      'collection-gap',
      '수집이 빠진 날. 한 주 전체(2024-09-09~13), 주중 하루(2024-06-05), 달의 마지막 거래일(2024-11-29)',
      gappedPrice()
    ),
    priceCase(
      'flat-65-weeks',
      '13번째 주에 첫 평균, 65번째 주에 첫 YoY. 변화가 없으면 null이 아니라 0이다',
      weekly(fill(65, 100))
    ),
    priceCase(
      'step-up',
      '13주는 100, 그 뒤 39주는 150, 마지막 13주는 200. 마지막 주 YoY는 정확히 100',
      weekly([...fill(13, 100), ...fill(39, 150), ...fill(13, 200)])
    ),
    priceCase(
      'negative-half-rounding',
      '마지막 주 YoY가 정확히 -3.125. 반올림은 양의 무한대 쪽이라 -3.12다(-3.13이 아니다)',
      weekly([...fill(13, 32_000), ...fill(39, 31_500), ...fill(13, 31_000)])
    ),
    naverCase(
      'naver-five-years',
      '일 단위 5년. 수요일에 시작해 월요일에 끝나므로 앞뒤가 잘린 주와 달을 버린다',
      { start: '2021-12-22', end: '2026-12-21', values: naverLong }
    ),
    naverCase(
      'naver-collection-gap',
      '수집이 빠진 날. 한 주 전체(2024-09-09~15)와 주중 이틀(2024-06-05~06)',
      {
        start: '2024-01-01',
        end: '2026-01-31',
        values: naverGap.filter(
          ({ date }) =>
            !between('2024-09-09', '2024-09-15')(date) &&
            !between('2024-06-05', '2024-06-06')(date)
        ),
      }
    ),
    naverCase(
      'naver-zero-base',
      '처음 20주는 실제 값이 0. 0은 그대로 0이고, 1년 전 평균이 0이면 YoY는 null이다',
      {
        start: '2024-01-01',
        end: '2025-06-29',
        values: zeroStart.map((date, index) => ({
          date,
          value: index < 140 ? 0 : 50 + (index % 51),
        })),
      }
    ),
    naverCase(
      'naver-all-zero',
      '검색이 한 번도 없으면 모두 0이고 YoY는 null이다',
      {
        start: '2024-01-01',
        end: '2025-06-29',
        values: zeroStart.map(date => ({ date, value: 0 })),
      }
    ),
    googleCase(
      'google-five-years',
      '일요일에 시작하는 주. 이름표는 다음 날 월요일이고, 두 달에 걸친 주는 날짜 수만큼 나눈다. 마지막 주는 미완성이라 버린다',
      {
        weeks: googleWeeks.map((week, index) => ({
          ...week,
          partial: index === googleWeeks.length - 1,
        })),
      }
    ),
    googleCase(
      'google-partial-peak',
      '최고점 100이 미완성 주에 있으면 버린 뒤 남은 주로 다시 100을 맞춘다. 가운데 한 주는 수집이 빠졌다',
      {
        weeks: Array.from({ length: 70 }, (_, index) => ({
          start: addDays('2024-01-07', index * 7),
          value: index === 69 ? 100 : 40 + (index % 11) * 4,
          partial: index === 69,
        })).filter((_, index) => index !== 30),
      }
    ),
  ]
}

/** 행 하나를 한 줄로 적어 차이를 읽기 쉽게 한다 */
export function serialize(value: unknown, indent = ''): string {
  const inner = `${indent}  `
  const flat = (item: unknown) =>
    JSON.stringify(item).replace(/([,:])(?=["\d\-{\[tfn])/g, '$1 ')
  if (Array.isArray(value)) {
    if (value.length === 0) return '[]'
    if (value.every(item => typeof item === 'string')) {
      const lines: string[] = []
      for (let i = 0; i < value.length; i += 10)
        lines.push(
          inner +
            value
              .slice(i, i + 10)
              .map(item => JSON.stringify(item))
              .join(', ')
        )
      return `[\n${lines.join(',\n')}\n${indent}]`
    }
    return `[\n${value.map(item => inner + flat(item)).join(',\n')}\n${indent}]`
  }
  if (value && typeof value === 'object') {
    const entries = Object.entries(value).map(
      ([key, item]) =>
        `${inner}${JSON.stringify(key)}: ${serialize(item, inner)}`
    )
    return `{\n${entries.join(',\n')}\n${indent}}`
  }
  return JSON.stringify(value)
}
