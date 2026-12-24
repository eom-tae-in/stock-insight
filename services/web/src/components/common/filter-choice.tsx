'use client'
import { ChevronDown } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

export function FilterTrigger({
  label,
  value,
}: {
  readonly label: string
  readonly value: string
}) {
  return (
    <DropdownMenuTrigger asChild>
      <Button
        variant="secondary"
        className="bg-card h-8 rounded-full px-3 max-md:h-10"
      >
        <span className="text-text-secondary">{label}</span>
        <span className="max-w-40 truncate">{value}</span>
        <ChevronDown aria-hidden />
      </Button>
    </DropdownMenuTrigger>
  )
}

/** 하나를 고르는 필터. 고른 값을 단추에 함께 보여 준다. */
export function FilterChoice<T extends string>({
  label,
  value,
  names,
  onChange,
}: {
  readonly label: string
  readonly value: T
  readonly names: Readonly<Record<T, string>>
  readonly onChange: (value: T) => void
}) {
  return (
    <DropdownMenu>
      <FilterTrigger label={label} value={names[value]} />
      <DropdownMenuContent align="start">
        <DropdownMenuRadioGroup
          value={value}
          onValueChange={next => next !== value && onChange(next as T)}
        >
          {(Object.entries(names) as [T, string][]).map(([id, name]) => (
            <DropdownMenuRadioItem key={id} value={id}>
              {name}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
