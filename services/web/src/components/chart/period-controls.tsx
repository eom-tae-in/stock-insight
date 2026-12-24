'use client'
import { Segmented } from '@/components/ui/segmented'
import { PERIODS, type Period, type PeriodId } from '@/lib/period'
import type { Interval } from '@/lib/types'

const INTERVALS = [
  { value: 'day', label: '일' },
  { value: 'week', label: '주' },
  { value: 'month', label: '월' },
] as const

export function PeriodControls({
  period,
  interval,
  onPeriod,
  onInterval,
}: {
  readonly period: Period
  readonly interval: Interval
  readonly onPeriod: (period: PeriodId) => void
  readonly onInterval: (interval: Interval) => void
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <Segmented
        label="기간"
        value={typeof period === 'string' ? period : ''}
        onChange={onPeriod}
        options={PERIODS.map(({ id, label }) => ({ value: id, label }))}
      />
      <Segmented
        label="보기 단위"
        value={interval}
        onChange={onInterval}
        options={INTERVALS}
      />
    </div>
  )
}
