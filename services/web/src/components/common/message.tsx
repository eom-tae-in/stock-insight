import type { ReactNode } from 'react'
import type { LucideIcon } from 'lucide-react'
import { cn } from '@/lib/utils'

/** 아이콘, 제목, 설명, 행동으로 된 안내. 빈 화면과 오류에 함께 쓴다. */
export function Message({
  icon: Icon,
  title,
  description,
  action,
  tone = 'brand',
  spin = false,
  as: Heading = 'h2',
  className,
}: {
  readonly icon: LucideIcon
  readonly title: string
  readonly description?: string
  readonly action?: ReactNode
  readonly tone?: 'brand' | 'danger' | 'warning'
  readonly spin?: boolean
  readonly as?: 'h1' | 'h2'
  readonly className?: string
}) {
  return (
    <div
      className={cn(
        'mx-auto flex max-w-[400px] flex-col items-center gap-4 px-4 py-10 text-center',
        className
      )}
    >
      <span
        className={cn(
          'flex size-14 items-center justify-center rounded-full',
          tone === 'brand' && 'bg-brand-subtle text-brand-text',
          tone === 'danger' && 'bg-danger-subtle text-danger',
          tone === 'warning' && 'bg-warning-subtle text-warning'
        )}
      >
        <Icon
          aria-hidden
          className={cn(
            'size-6',
            spin && 'animate-spin motion-reduce:animate-none'
          )}
        />
      </span>
      <div className="flex flex-col gap-1.5">
        <Heading className="text-lg leading-7 font-semibold">{title}</Heading>
        {description && (
          <p className="text-text-secondary text-sm leading-[22px] text-balance">
            {description}
          </p>
        )}
      </div>
      {action}
    </div>
  )
}
