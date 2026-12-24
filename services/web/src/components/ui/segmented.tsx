'use client'
import type { ReactNode } from 'react'
import { RadioGroup } from 'radix-ui'
import { cn } from '@/lib/utils'

export function Segmented<T extends string>({
  label,
  value,
  onChange,
  options,
  className,
}: {
  readonly label: string
  /** 고른 것이 없으면 빈 문자열 */
  readonly value: T | ''
  readonly onChange: (value: T) => void
  readonly options: readonly {
    readonly value: T
    readonly label: ReactNode
    /** 아이콘만 있을 때 읽어 줄 이름 */
    readonly name?: string
  }[]
  readonly className?: string
}) {
  return (
    <RadioGroup.Root
      aria-label={label}
      value={value}
      onValueChange={next => onChange(next as T)}
      orientation="horizontal"
      className={cn(
        'bg-surface-raised flex w-fit gap-0 rounded-md p-[3px]',
        className
      )}
    >
      {options.map(option => (
        <RadioGroup.Item
          key={option.value}
          value={option.value}
          aria-label={option.name}
          title={option.name}
          className="text-text-secondary data-[state=checked]:bg-brand-subtle data-[state=checked]:text-brand-text rounded-control hover:text-foreground flex h-7 min-w-7 items-center justify-center px-3 text-xs font-medium whitespace-nowrap transition-colors data-[state=checked]:font-semibold max-md:h-8 max-sm:px-2.5"
        >
          {option.label}
        </RadioGroup.Item>
      ))}
    </RadioGroup.Root>
  )
}
