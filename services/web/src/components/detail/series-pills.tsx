'use client'
import { X } from 'lucide-react'
import type { ChartLine } from '@/components/chart/model'
import { cn } from '@/lib/utils'

const COLORS: Readonly<Record<string, string>> = {
  price: 'border-chart-price',
  interest: 'border-chart-interest',
  'keyword-2': 'border-chart-keyword-2',
  'keyword-3': 'border-chart-keyword-3',
}

export type Pill = {
  readonly key: string
  readonly name: string
  readonly look: Pick<ChartLine, 'color' | 'style'>
  readonly loading: boolean
}

/** 범례. 마우스를 올리거나 누르면 그 선만 진해진다. */
export function SeriesPills({
  pills,
  highlighted,
  onHighlight,
  onRemove,
}: {
  /** 첫 번째가 기준이라 뺄 수 없다 */
  readonly pills: readonly Pill[]
  readonly highlighted?: string
  readonly onHighlight: (key: string | undefined) => void
  readonly onRemove: (key: string) => void
}) {
  return pills.map(({ key, name, look, loading }, index) => (
    <span
      key={key}
      onPointerEnter={event =>
        event.pointerType === 'mouse' && onHighlight(key)
      }
      onPointerLeave={event =>
        event.pointerType === 'mouse' && onHighlight(undefined)
      }
      className={cn(
        'bg-card flex h-8 max-w-full items-center rounded-full border text-[13px] font-medium max-md:h-10',
        highlighted === key && 'border-border-strong'
      )}
    >
      <button
        type="button"
        aria-pressed={highlighted === key}
        aria-label={`${name} 선만 진하게 보기`}
        onClick={event => {
          // 마우스는 올리는 것으로 이미 고른 상태다.
          const { pointerType } = event.nativeEvent as PointerEvent
          if (pointerType !== 'mouse')
            onHighlight(highlighted === key ? undefined : key)
        }}
        className={cn(
          'flex h-full min-w-0 items-center gap-2 rounded-full pl-3',
          index === 0 ? 'pr-3' : 'pr-1'
        )}
      >
        <span
          aria-hidden
          className={cn('w-3.5 shrink-0 border-t-[3px]', COLORS[look.color], {
            'border-dashed': look.style === 'dashed',
            'border-dotted': look.style === 'dotted',
            'animate-pulse': loading,
          })}
        />
        <span title={name} className="max-w-40 truncate md:max-w-72">
          {name}
        </span>
      </button>
      {index > 0 && (
        <button
          type="button"
          aria-label={`${name} 빼기`}
          onClick={() => onRemove(key)}
          className="text-text-secondary hover:text-foreground flex h-full w-8 items-center justify-center rounded-full max-md:w-10"
        >
          <X aria-hidden className="size-3.5" />
        </button>
      )}
    </span>
  ))
}
