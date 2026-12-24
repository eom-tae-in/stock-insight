'use client'
import Link from 'next/link'
import { Info, TriangleAlert, X } from 'lucide-react'
import { useDismissNotice, useNoticeBanner } from '@/lib/api/notices'
import { cn } from '@/lib/utils'

/** 배너는 한 번에 하나다. 안내는 닫으면 다시 뜨지 않고, 주의는 닫을 수 없다. */
export function NoticeBanner() {
  const { data } = useNoticeBanner()
  const dismiss = useDismissNotice()
  if (!data) return null
  const caution = data.level === 'CAUTION'
  const Icon = caution ? TriangleAlert : Info
  return (
    <section
      aria-label="공지"
      className={cn(
        'flex min-h-10 items-center gap-2 px-8 text-[13px] leading-5 max-md:px-4',
        caution
          ? 'bg-warning-subtle text-warning'
          : 'bg-brand-subtle text-brand-text'
      )}
    >
      <Icon aria-hidden className="size-4 shrink-0" />
      <Link
        href={`/notices/${data.notice_id}`}
        className="min-w-0 flex-1 truncate py-2.5 font-medium hover:underline"
      >
        {data.title}
      </Link>
      {!caution && (
        <button
          type="button"
          aria-label="공지 닫기"
          onClick={() => dismiss.mutate(data.notice_id)}
          className="-mr-2 flex size-10 shrink-0 items-center justify-center"
        >
          <X aria-hidden className="size-4" />
        </button>
      )}
    </section>
  )
}
