import type { Notice } from '@/lib/types'
import { cn } from '@/lib/utils'

export function LevelTag({ level }: { readonly level: Notice['level'] }) {
  return (
    <span
      className={cn(
        'rounded-control shrink-0 px-1.5 py-0.5 text-[11px] leading-4 font-semibold',
        level === 'CAUTION'
          ? 'bg-warning-subtle text-warning'
          : 'bg-brand-subtle text-brand-text'
      )}
    >
      {level === 'CAUTION' ? '주의' : '안내'}
    </span>
  )
}
