import {
  Clock,
  Minus,
  MoveDownRight,
  MoveUpRight,
  type LucideIcon,
} from 'lucide-react'
import { describeRelation, type RelationView } from '@/lib/relation'
import type { Relation } from '@/lib/types'
import { cn } from '@/lib/utils'

const ICONS: Readonly<
  Record<RelationView['direction'], readonly [LucideIcon, string]>
> = {
  SAME: [MoveUpRight, 'text-chart-interest'],
  OPPOSITE: [MoveDownRight, 'text-relation-opposite'],
  NONE: [Minus, 'text-text-tertiary'],
  UNKNOWN: [Clock, 'text-text-tertiary'],
}

export function RelationSentence({
  relation,
  className,
}: {
  readonly relation: Relation
  readonly className?: string
}) {
  const { text, direction, label } = describeRelation(relation)
  const [Icon, color] = ICONS[direction]
  return (
    <p
      className={cn(
        'flex min-h-[30px] items-center gap-2 text-[13px] leading-5 font-medium',
        className
      )}
    >
      <Icon aria-hidden className={cn('size-4 shrink-0', color)} />
      <span className="min-w-0 flex-1">{text}</span>
      {label && (
        <span className="bg-surface-raised shrink-0 rounded-full border px-2.5 text-xs leading-5 font-semibold">
          {label}
        </span>
      )}
    </p>
  )
}
