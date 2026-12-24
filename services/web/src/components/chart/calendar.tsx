'use client'
import { useEffect, useRef, useState, type KeyboardEvent } from 'react'
import { ChevronLeft, ChevronRight } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { addDays, monthsBefore, type Bounds } from '@/lib/period'
import { cn } from '@/lib/utils'

const WEEKDAYS = ['일', '월', '화', '수', '목', '금', '토'] as const
const STEPS: Readonly<Record<string, number>> = {
  ArrowLeft: -1,
  ArrowRight: 1,
  ArrowUp: -7,
  ArrowDown: 7,
}

const clamp = (date: string, { from, to }: Bounds) =>
  date < from ? from : date > to ? to : date

/** 달력. 방향키로 옮기고 Enter로 고른다. 고를 수 없는 날은 누를 수 없다. */
export function Calendar({
  value,
  start,
  end,
  bounds,
  label,
  onChange,
}: {
  /** 지금 고친 칸의 날짜. 비었거나 틀렸으면 null */
  readonly value: string | null
  readonly start: string | null
  readonly end: string | null
  readonly bounds: Bounds
  readonly label: string
  readonly onChange: (date: string) => void
}) {
  const [focused, setFocused] = useState(() =>
    clamp(value ?? bounds.to, bounds)
  )
  const grid = useRef<HTMLDivElement>(null)
  const moved = useRef(false)
  useEffect(() => {
    if (!moved.current) return
    moved.current = false
    grid.current
      ?.querySelector<HTMLElement>(`[data-date="${focused}"]`)
      ?.focus()
  }, [focused])

  const [year, month] = focused.split('-').map(Number)
  const first = `${focused.slice(0, 7)}-01`
  const blanks = new Date(`${first}T00:00:00Z`).getUTCDay()
  const days = new Date(Date.UTC(year, month, 0)).getUTCDate()
  const canGoBack = first > bounds.from
  const canGoOn = addDays(first, days) <= bounds.to
  const turn = (months: number) =>
    setFocused(clamp(monthsBefore(focused, -months), bounds))

  const onKeyDown = (event: KeyboardEvent) => {
    const step = STEPS[event.key]
    if (step === undefined) return
    event.preventDefault()
    moved.current = true
    setFocused(clamp(addDays(focused, step), bounds))
  }

  return (
    <div>
      <div className="flex items-center justify-between">
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="지난달"
          disabled={!canGoBack}
          onClick={() => turn(-1)}
        >
          <ChevronLeft />
        </Button>
        <p aria-live="polite" className="text-sm font-semibold">
          {year}년 {month}월
        </p>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="다음 달"
          disabled={!canGoOn}
          onClick={() => turn(1)}
        >
          <ChevronRight />
        </Button>
      </div>
      <div
        aria-hidden
        className="text-text-secondary mt-1 grid grid-cols-7 text-center text-xs leading-8"
      >
        {WEEKDAYS.map(day => (
          <span key={day}>{day}</span>
        ))}
      </div>
      <div
        ref={grid}
        role="group"
        aria-label={label}
        onKeyDown={onKeyDown}
        className="grid grid-cols-7 gap-0.5"
      >
        {Array.from({ length: days }, (_, index) => {
          const date = addDays(first, index)
          const edge = date === start || date === end
          return (
            <button
              key={date}
              type="button"
              data-date={date}
              tabIndex={date === focused ? 0 : -1}
              aria-label={`${year}년 ${month}월 ${index + 1}일`}
              aria-pressed={date === value}
              disabled={date < bounds.from || date > bounds.to}
              style={index === 0 ? { gridColumnStart: blanks + 1 } : undefined}
              onClick={() => {
                setFocused(date)
                onChange(date)
              }}
              className={cn(
                'focus-visible:ring-ring h-9 rounded-md text-[13px] tabular-nums outline-none focus-visible:ring-2 disabled:opacity-30',
                edge
                  ? 'bg-primary text-primary-foreground font-semibold'
                  : start && end && date > start && date < end
                    ? 'bg-brand-subtle'
                    : 'hover:bg-surface-raised'
              )}
            >
              {index + 1}
            </button>
          )
        })}
      </div>
    </div>
  )
}
