import type { ReactNode } from 'react'

/** 설정 한 줄. 이름과 설명이 왼쪽, 바꾸는 것이 오른쪽이다. */
export function Setting({
  title,
  description,
  children,
}: {
  readonly title: string
  readonly description?: ReactNode
  readonly children?: ReactNode
}) {
  return (
    <section className="bg-card flex items-center justify-between gap-3 rounded-lg border p-5 max-md:p-4">
      <div className="min-w-0 flex-1">
        <h2 className="text-[15px] leading-6 font-semibold">{title}</h2>
        {description && (
          <div className="text-text-secondary text-[13px] leading-5 wrap-anywhere break-keep">
            {description}
          </div>
        )}
      </div>
      {children}
    </section>
  )
}
