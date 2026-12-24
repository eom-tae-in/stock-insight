'use client'
import type { ComponentProps, ReactNode } from 'react'
import { Search } from 'lucide-react'
import { cn } from '@/lib/utils'

export function SearchField({
  className,
  trailing,
  ...props
}: ComponentProps<'input'> & { readonly trailing?: ReactNode }) {
  return (
    <label
      className={cn(
        'bg-surface-raised focus-within:border-primary flex h-[38px] items-center gap-2.5 rounded-md border px-3 max-md:h-11',
        className
      )}
    >
      <Search aria-hidden className="text-text-secondary size-4 shrink-0" />
      <input
        type="text"
        autoComplete="off"
        autoCorrect="off"
        spellCheck={false}
        maxLength={100}
        className="placeholder:text-text-tertiary min-w-0 flex-1 bg-transparent text-sm outline-none max-md:text-base"
        {...props}
      />
      {trailing}
    </label>
  )
}

export function Kbd({ children }: { readonly children: ReactNode }) {
  return (
    <kbd className="bg-card text-text-secondary rounded-[6px] border px-1.5 py-0.5 font-sans text-[11px] leading-4 font-medium">
      {children}
    </kbd>
  )
}
