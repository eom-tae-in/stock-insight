'use client'
import { useState } from 'react'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import { Segmented } from '@/components/ui/segmented'
import { PERIODS, periodRange, type Period } from '@/lib/period'
import type { Interval } from '@/lib/types'
import { cn } from '@/lib/utils'
import { RangeForm } from './range-form'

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
  readonly onPeriod: (period: Period) => void
  readonly onInterval: (interval: Interval) => void
}) {
  const [open, setOpen] = useState(false)
  const custom = typeof period === 'object'
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div className="bg-surface-raised flex rounded-md max-sm:w-full">
        <Segmented
          label="기간"
          value={custom ? '' : period}
          onChange={onPeriod}
          options={PERIODS.map(({ id, label }) => ({ value: id, label }))}
          className="pr-0 max-sm:flex-1 max-sm:[&>*]:flex-1"
        />
        <Popover open={open} onOpenChange={setOpen}>
          <PopoverTrigger
            aria-label="기간 직접 입력"
            className={cn(
              'rounded-control text-text-secondary hover:text-foreground focus-visible:ring-ring my-[3px] mr-[3px] h-7 px-3 text-xs font-medium outline-none focus-visible:ring-2 max-md:h-8 max-sm:px-2.5',
              custom && 'bg-brand-subtle text-brand-text font-semibold'
            )}
          >
            직접
          </PopoverTrigger>
          <PopoverContent
            align="start"
            collisionPadding={16}
            aria-label="기간 직접 입력"
            className="w-80 max-w-[calc(100vw-2rem)] p-4"
          >
            <RangeForm
              initial={periodRange(period)}
              onApply={range => {
                onPeriod(range)
                setOpen(false)
              }}
              onCancel={() => setOpen(false)}
            />
          </PopoverContent>
        </Popover>
      </div>
      <Segmented
        label="보기 단위"
        value={interval}
        onChange={onInterval}
        options={INTERVALS}
        className="max-sm:w-full max-sm:[&>*]:flex-1"
      />
    </div>
  )
}
