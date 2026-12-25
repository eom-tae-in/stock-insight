'use client'
import type { ReactNode } from 'react'
import { KeywordIcon, StockIcon } from '@/components/common/entity-icon'
import { describeConditions, marketName, providerName } from '@/lib/format'
import type { KeywordRequest } from '@/lib/api/queries'
import type { Stock } from '@/lib/types'
import { cn } from '@/lib/utils'

export type Option =
  | {
      readonly type: 'stock'
      readonly id: string
      readonly stock: Pick<
        Stock,
        'series_key' | 'name' | 'ticker' | 'market' | 'product_type'
      >
    }
  | {
      readonly type: 'keyword'
      readonly id: string
      readonly request: KeywordRequest
      /** 저장한 카드에서 고른 것은 키를 이미 안다. */
      readonly seriesKey?: string
    }

/** 널리 알려진 미국 종목만 한글 이름이 있다. */
export const NO_STOCK =
  '이름이 같은 종목은 없어요. 미국 종목은 영문 이름이나 종목 코드로도 찾아 보세요.'

export const stockOption = (stock: Stock): Option => ({
  type: 'stock',
  id: stock.series_key,
  stock,
})

/** 친 말은 언제나 키워드로도 볼 수 있다. */
export const keywordOptions = (keyword: string): Option[] => [
  {
    type: 'keyword',
    id: `NAVER ${keyword}`,
    request: { provider: 'NAVER', keyword },
  },
  {
    type: 'keyword',
    id: `GOOGLE ${keyword}`,
    request: { provider: 'GOOGLE', keyword, geo: 'WW' },
  },
]

export const optionHref = (option: Option): string => {
  if (option.type === 'stock')
    return `/preview/stock?${new URLSearchParams({
      key: option.stock.series_key,
      ticker: option.stock.ticker,
    })}`
  const { provider, keyword, geo } = option.request
  return `/preview/keyword?${new URLSearchParams({
    provider,
    keyword,
    ...(geo && { geo }),
  })}`
}

export function OptionRow({
  option,
  selected,
  trailing,
  id,
  onSelect,
  onHover,
  disabled = false,
}: {
  readonly option: Option
  readonly selected: boolean
  readonly trailing?: ReactNode
  readonly id: string
  readonly onSelect: () => void
  readonly onHover?: () => void
  readonly disabled?: boolean
}) {
  const [title, sub, badge] =
    option.type === 'stock'
      ? [
          option.stock.name,
          `${option.stock.ticker} · ${marketName(option.stock.market)}`,
          option.stock.product_type === 'STOCK'
            ? null
            : option.stock.product_type,
        ]
      : [
          option.request.keyword,
          `${providerName(option.request.provider)} · ${
            option.seriesKey
              ? '저장한 키워드'
              : option.request.geo
                ? describeConditions(option.request)
                : '한국'
          }`,
          null,
        ]
  return (
    <div
      id={id}
      role="option"
      aria-selected={selected}
      aria-disabled={disabled}
      tabIndex={onHover || disabled ? undefined : 0}
      onClick={disabled ? undefined : onSelect}
      onKeyDown={event => {
        if (event.key !== 'Enter' && event.key !== ' ') return
        event.preventDefault()
        if (!disabled) onSelect()
      }}
      onPointerMove={onHover}
      className={cn(
        'focus-visible:ring-ring flex min-h-[58px] items-center gap-3 rounded-md px-3 py-2 outline-none focus-visible:ring-2 focus-visible:ring-inset',
        disabled
          ? 'cursor-not-allowed opacity-60'
          : 'hover:bg-surface-raised cursor-pointer',
        selected && 'bg-surface-raised'
      )}
    >
      {option.type === 'stock' ? (
        <StockIcon name={option.stock.name} ticker={option.stock.ticker} />
      ) : (
        <KeywordIcon />
      )}
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2">
          <span className="truncate text-sm font-semibold">{title}</span>
          {badge && (
            <span className="bg-surface-raised text-text-secondary rounded-full border px-2 text-[11px] leading-[18px] font-medium">
              {badge}
            </span>
          )}
        </span>
        <span className="text-text-secondary block text-xs leading-[18px]">
          {sub}
        </span>
      </span>
      {trailing}
    </div>
  )
}
