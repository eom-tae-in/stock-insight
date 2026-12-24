import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

export function MetricCard({
  label,
  value,
  note,
  tone,
}: {
  readonly label: string
  /** 계산할 수 없으면 null. "—"로 보이고 note에 이유를 적는다. */
  readonly value: string | null
  readonly note: ReactNode
  readonly tone?: 'up' | 'down' | 'interest'
}) {
  return (
    <div className="bg-card rounded-lg border p-4 max-lg:last:odd:col-span-2">
      <p className="text-text-secondary text-xs leading-4 font-medium">
        {label}
      </p>
      <p
        className={cn(
          'mt-1 text-xl leading-7 font-semibold',
          value !== null && tone === 'up' && 'text-up',
          value !== null && tone === 'down' && 'text-down',
          value !== null && tone === 'interest' && 'text-chart-interest'
        )}
      >
        {value ?? '—'}
      </p>
      <p className="text-text-secondary mt-1 text-xs leading-4">{note}</p>
    </div>
  )
}
