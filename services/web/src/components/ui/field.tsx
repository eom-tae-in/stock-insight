import type { ComponentProps, ReactNode } from 'react'
import { cn } from '@/lib/utils'

/** 이름표가 위에 있는 입력 칸. 칸은 하나만 넣는다. */
export function Field({
  label,
  hint,
  children,
}: {
  readonly label: string
  readonly hint?: string
  readonly children: ReactNode
}) {
  return (
    <label className="flex min-w-0 flex-1 flex-col gap-1.5 text-[13px] leading-5 font-medium">
      {label}
      {children}
      {hint && (
        <span className="text-text-tertiary text-xs leading-4 font-normal">
          {hint}
        </span>
      )}
    </label>
  )
}

const box =
  'bg-surface-raised placeholder:text-text-tertiary focus-visible:border-primary w-full rounded-md border px-3 text-sm font-normal outline-none max-md:text-base'

export function Input({ className, ...props }: ComponentProps<'input'>) {
  return (
    <input className={cn(box, 'h-[38px] max-md:h-11', className)} {...props} />
  )
}

export function Textarea({ className, ...props }: ComponentProps<'textarea'>) {
  return (
    <textarea
      className={cn(box, 'py-2 leading-[22px]', className)}
      {...props}
    />
  )
}
