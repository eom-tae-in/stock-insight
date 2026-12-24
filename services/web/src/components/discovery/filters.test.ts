import { expect, it } from 'vitest'
import { defaultChoices, toFilters } from './filters'

it('국내는 거래대금 10억 원 이상, 미국은 제한 없이 시작하고 레버리지는 뺀다', () => {
  expect(toFilters(defaultChoices('KR'))).toEqual({
    min_average_trading_value: 1_000_000_000,
    include_leveraged: false,
  })
  expect(toFilters(defaultChoices('US'))).toEqual({
    min_average_trading_value: 0,
    include_leveraged: false,
  })
})

it('고른 조건만 보낸다', () => {
  expect(
    toFilters({
      market: 'KOSDAQ',
      trading: '0',
      cap: '1000000000000',
      product: 'FUND',
      leveraged: true,
    })
  ).toEqual({
    markets: ['KOSDAQ'],
    product_types: ['ETF', 'ETN'],
    min_average_trading_value: 0,
    min_market_cap: 1_000_000_000_000,
    include_leveraged: true,
  })
})
