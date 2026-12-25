'use client'
import { useId, useRef, useState } from 'react'
import { CalendarDays } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { longDate } from '@/lib/format'
import {
  dateError,
  maskDate,
  monthsBefore,
  parseDate,
  rangeError,
  today,
} from '@/lib/period'
import { cn } from '@/lib/utils'
import { Calendar } from './calendar'
import type { DateRange } from './model'

type Side = 'from' | 'to'
const LABELS = { from: '시작일', to: '종료일' } as const

/** 기간 직접 입력. 오류는 칸을 벗어나거나 적용할 때 띄우고, 고치기 시작하면 지운다. */
export function RangeForm({
  initial,
  onApply,
  onCancel,
}: {
  readonly initial: DateRange
  readonly onApply: (range: DateRange) => void
  readonly onCancel: () => void
}) {
  const id = useId()
  const [text, setText] = useState({
    from: longDate(initial.from),
    to: longDate(initial.to),
  })
  const [errors, setErrors] = useState<Readonly<Partial<Record<Side, string>>>>(
    {}
  )
  const [open, setOpen] = useState<Side | null>(null)
  const from = parseDate(text.from)
  const to = parseDate(text.to)
  const bounds = { from: monthsBefore(today(), 60), to: today() }

  const end = useRef<HTMLInputElement>(null)

  const change = (side: Side, value: string) => {
    setText({ ...text, [side]: maskDate(value) })
    setErrors({})
  }
  /** 두 날짜가 모두 맞을 때만 순서와 길이를 본다. */
  const check = (sides: readonly Side[]) => {
    const found: Partial<Record<Side, string>> = {}
    for (const side of sides) {
      const error = dateError(text[side])
      if (error) found[side] = error
    }
    if (from && to && !dateError(text.from) && !dateError(text.to)) {
      const error = rangeError(from, to)
      if (error) found.from = error
    }
    setErrors(found)
    return Object.keys(found).length === 0
  }

  return (
    <form
      noValidate
      className="flex flex-col gap-3"
      onSubmit={event => {
        event.preventDefault()
        if (check(['from', 'to']) && from && to) onApply({ from, to })
      }}
    >
      {(['from', 'to'] as const).map(side => (
        <div key={side}>
          <label
            htmlFor={`${id}-${side}`}
            className="text-text-secondary text-[13px] leading-5 font-medium"
          >
            {LABELS[side]}
          </label>
          <div
            className={cn(
              'bg-surface-raised focus-within:border-primary mt-1 flex h-11 items-center rounded-md border pr-1 pl-3.5',
              errors[side] && 'border-danger focus-within:border-danger'
            )}
          >
            <input
              id={`${id}-${side}`}
              ref={side === 'to' ? end : undefined}
              inputMode="numeric"
              autoComplete="off"
              placeholder="20250301"
              value={text[side]}
              aria-invalid={errors[side] !== undefined}
              aria-describedby={
                errors[side] ? `${id}-${side}-error` : undefined
              }
              onChange={event => change(side, event.target.value)}
              onKeyDown={event => {
                // 시작일을 다 치고 Tab을 누르면 달력 단추를 건너 종료일로 간다.
                if (side === 'to' || event.key !== 'Tab' || event.shiftKey)
                  return
                if (dateError(text.from)) return
                event.preventDefault()
                end.current?.focus()
                end.current?.select()
              }}
              onBlur={event => {
                // 취소나 달력을 누르는 것은 입력을 마친 것이 아니다.
                if (!event.relatedTarget?.closest('[data-skip-check]'))
                  check([side])
              }}
              className="placeholder:text-text-tertiary min-w-0 flex-1 bg-transparent text-sm tabular-nums outline-none max-md:text-base"
            />
            <Button
              variant="ghost"
              size="icon"
              data-skip-check
              aria-label={`${LABELS[side]}을 달력에서 고르기`}
              aria-expanded={open === side}
              onClick={event => {
                event.preventDefault()
                setOpen(open === side ? null : side)
              }}
              type="button"
            >
              <CalendarDays className="text-text-secondary" />
            </Button>
          </div>
          {errors[side] && (
            <p
              id={`${id}-${side}-error`}
              role="alert"
              className="text-danger mt-1.5 text-xs leading-4"
            >
              {errors[side]}
            </p>
          )}
        </div>
      ))}
      {open && (
        <div data-skip-check>
          <Calendar
            key={open}
            label={`${LABELS[open]} 고르기`}
            value={open === 'from' ? from : to}
            start={from}
            end={to}
            bounds={bounds}
            onChange={date => change(open, date)}
          />
        </div>
      )}
      <div className="flex justify-end gap-2">
        <Button
          type="button"
          variant="secondary"
          data-skip-check
          onClick={onCancel}
        >
          취소
        </Button>
        <Button type="submit">적용</Button>
      </div>
    </form>
  )
}
