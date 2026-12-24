'use client'
import { FilterChoice } from '@/components/common/filter-choice'
import { Button } from '@/components/ui/button'
import type { DiscoveryFilters } from '@/lib/api/queries'
import { cn } from '@/lib/utils'

type Country = 'KR' | 'US'
export type Choices = {
  readonly market: string
  readonly trading: string
  readonly cap: string
  readonly product: keyof typeof PRODUCTS
  readonly leveraged: boolean
}

const MARKETS = {
  KR: { ALL: '전체', KOSPI: '코스피', KOSDAQ: '코스닥' },
  US: {
    ALL: '전체',
    NASDAQ: '나스닥',
    NYSE: 'NYSE',
    NYSE_ARCA: 'NYSE Arca',
    AMEX: 'AMEX',
    CBOE: 'Cboe',
  },
} as const
const PRODUCTS = {
  ALL: '주식 · ETF·ETN',
  STOCK: '주식',
  FUND: 'ETF·ETN',
} as const

// 값은 그 나라 통화다. 숫자 모양의 키는 작은 것부터 놓이므로 0이 맨 앞이다.
const TRADING = {
  KR: {
    '0': '전체',
    '100000000': '1억 원 이상',
    '1000000000': '10억 원 이상',
    '10000000000': '100억 원 이상',
  },
  US: {
    '0': '전체',
    '1000000': '100만 달러 이상',
    '10000000': '1,000만 달러 이상',
    '100000000': '1억 달러 이상',
  },
} as const
const CAP = {
  KR: {
    '0': '전체',
    '100000000000': '1,000억 원 이상',
    '1000000000000': '1조 원 이상',
    '10000000000000': '10조 원 이상',
  },
  US: {
    '0': '전체',
    '1000000000': '10억 달러 이상',
    '10000000000': '100억 달러 이상',
    '100000000000': '1,000억 달러 이상',
  },
} as const

/** 국내는 거래가 적은 종목을 기본으로 뺀다(화면 명세 7장). */
export const defaultChoices = (country: Country): Choices => ({
  market: 'ALL',
  trading: country === 'KR' ? '1000000000' : '0',
  cap: '0',
  product: 'ALL',
  leveraged: false,
})

export function toFilters(choices: Choices): DiscoveryFilters {
  return {
    ...(choices.market !== 'ALL' && { markets: [choices.market] }),
    ...(choices.product !== 'ALL' && {
      product_types: choices.product === 'STOCK' ? ['STOCK'] : ['ETF', 'ETN'],
    }),
    min_average_trading_value: Number(choices.trading),
    ...(choices.cap !== '0' && { min_market_cap: Number(choices.cap) }),
    include_leveraged: choices.leveraged,
  }
}

export function Filters({
  country,
  value,
  onChange,
}: {
  readonly country: Country
  readonly value: Choices
  readonly onChange: (value: Choices) => void
}) {
  const set = (patch: Partial<Choices>) => onChange({ ...value, ...patch })
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap gap-2">
        <FilterChoice<string>
          label="시장"
          value={value.market}
          names={MARKETS[country]}
          onChange={market => set({ market })}
        />
        <FilterChoice<string>
          label="거래대금"
          value={value.trading}
          names={TRADING[country]}
          onChange={trading => set({ trading })}
        />
        <FilterChoice<string>
          label="시가총액"
          value={value.cap}
          names={CAP[country]}
          onChange={cap => set({ cap })}
        />
        <FilterChoice
          label="종류"
          value={value.product}
          names={PRODUCTS}
          onChange={product => set({ product })}
        />
        <Button
          variant="secondary"
          aria-pressed={value.leveraged}
          onClick={() => set({ leveraged: !value.leveraged })}
          className={cn(
            'bg-card h-8 rounded-full px-3 max-md:h-10',
            value.leveraged && 'bg-brand-subtle text-brand-text'
          )}
        >
          레버리지·인버스
        </Button>
      </div>
      <p className="text-text-secondary text-xs">
        {value.leveraged
          ? '레버리지·인버스를 포함해서 보고 있어요'
          : '레버리지·인버스도 포함해서 볼 수 있어요'}
      </p>
    </div>
  )
}
