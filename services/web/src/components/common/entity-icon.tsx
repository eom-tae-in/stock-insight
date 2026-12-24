import { Hash } from 'lucide-react'
import { cn } from '@/lib/utils'

const TONES = [
  'bg-[#2563eb]/16 text-[#1d4ed8] dark:text-[#93b4ff]',
  'bg-[#0d9488]/16 text-[#0f766e] dark:text-[#5eead4]',
  'bg-[#ea6a0a]/16 text-[#b45309] dark:text-[#fdba74]',
  'bg-[#db2777]/16 text-[#be185d] dark:text-[#f9a8d4]',
  'bg-[#7a45f0]/16 text-[#5a30d6] dark:text-[#c0a8ff]',
  'bg-[#64748b]/16 text-[#475569] dark:text-[#cbd5e1]',
] as const

/** 같은 종목은 늘 같은 색이 되도록 코드로 고른다. 로고 이미지는 쓰지 않는다. */
const toneOf = (ticker: string) =>
  TONES[
    [...ticker].reduce((sum, letter) => sum + (letter.codePointAt(0) ?? 0), 0) %
      TONES.length
  ]

const SIZES = {
  sm: 'size-8 text-xs',
  md: 'size-9 text-[13px]',
  lg: 'size-12 text-base',
} as const

export function StockIcon({
  name,
  ticker,
  size = 'md',
}: {
  readonly name: string
  readonly ticker: string
  readonly size?: keyof typeof SIZES
}) {
  return (
    <span
      aria-hidden
      className={cn(
        'flex shrink-0 items-center justify-center rounded-full font-semibold',
        SIZES[size],
        toneOf(ticker)
      )}
    >
      {[...name][0]?.toUpperCase()}
    </span>
  )
}

export function KeywordIcon({
  size = 'md',
}: {
  readonly size?: keyof typeof SIZES
}) {
  return (
    <span
      aria-hidden
      className={cn(
        'bg-brand-subtle text-brand-text flex shrink-0 items-center justify-center rounded-md',
        SIZES[size]
      )}
    >
      <Hash className={size === 'lg' ? 'size-[22px]' : 'size-4'} />
    </span>
  )
}
