import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'

/**
 * 관리자 화면의 표. PC에서는 표로, 모바일에서는 한 줄이 카드 하나로 보인다.
 * 모바일에서도 표로 읽히게 role을 남긴다.
 */
export function Rows({
  label,
  columns,
  children,
}: {
  readonly label: string
  readonly columns: readonly string[]
  readonly children: ReactNode
}) {
  return (
    <div className="bg-card overflow-hidden rounded-lg border">
      <table
        role="table"
        aria-label={label}
        className="w-full text-sm max-md:block"
      >
        <thead role="rowgroup" className="max-md:sr-only">
          <tr role="row">
            {columns.map(column => (
              <th
                key={column}
                role="columnheader"
                scope="col"
                className="text-text-tertiary px-5 pt-4 pb-2 text-left text-xs font-medium"
              >
                {column}
              </th>
            ))}
            <th role="columnheader" scope="col">
              <span className="sr-only">할 일</span>
            </th>
          </tr>
        </thead>
        <tbody
          role="rowgroup"
          className="divide-border-subtle divide-y max-md:block"
        >
          {children}
        </tbody>
      </table>
    </div>
  )
}

export function Row({
  name,
  cells,
  action,
}: {
  readonly name: ReactNode
  /** 모바일에서는 이름표를 붙여 보인다 */
  readonly cells: readonly {
    readonly label: string
    readonly value: ReactNode
    readonly className?: string
  }[]
  readonly action?: ReactNode
}) {
  return (
    <tr
      role="row"
      className="max-md:grid max-md:grid-cols-[1fr_auto] max-md:gap-x-3 max-md:gap-y-1 max-md:p-4"
    >
      <th
        role="rowheader"
        scope="row"
        className="min-w-0 px-5 py-3 text-left font-semibold break-words max-md:col-start-1 max-md:p-0"
      >
        {name}
      </th>
      {cells.map(({ label, value, className }) => (
        <td
          key={label}
          role="cell"
          className={cn(
            'text-text-secondary px-5 py-3 tabular-nums max-md:col-start-1 max-md:p-0 max-md:text-[13px] max-md:leading-5',
            className
          )}
        >
          <span aria-hidden className="text-text-tertiary mr-2 md:hidden">
            {label}
          </span>
          {value}
        </td>
      ))}
      <td
        role="cell"
        className="px-5 py-3 text-right max-md:col-start-2 max-md:row-start-1 max-md:row-end-5 max-md:self-center max-md:p-0"
      >
        <div className="flex justify-end gap-2 max-md:flex-col">{action}</div>
      </td>
    </tr>
  )
}

const TONES = {
  success: 'bg-success-subtle text-success',
  warning: 'bg-warning-subtle text-warning',
  danger: 'bg-danger-subtle text-danger',
  neutral: 'bg-surface-raised text-text-secondary',
} as const

export function StateTag({
  tone,
  children,
}: {
  readonly tone: keyof typeof TONES
  readonly children: ReactNode
}) {
  return (
    <span
      className={cn(
        'rounded-control inline-flex items-center gap-1.5 px-2 py-0.5 text-xs leading-5 font-medium whitespace-nowrap',
        TONES[tone]
      )}
    >
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {children}
    </span>
  )
}
