'use client'
import Link from 'next/link'
import { Megaphone } from 'lucide-react'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { PageTitle } from '@/components/layout/page-title'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useNotices } from '@/lib/api/notices'
import { koreanDate } from '@/lib/format'
import { LevelTag } from './level-tag'

export function NoticesPage() {
  const { data, error, refetch } = useNotices()
  return (
    <div className="mx-auto flex max-w-[960px] flex-col gap-4">
      <PageTitle text="공지" />
      <h1 className="text-2xl leading-8 font-semibold">공지</h1>
      <div className="bg-card rounded-lg border">
        {error ? (
          <NoticeError error={error} onRetry={refetch} />
        ) : !data ? (
          <Skeleton className="m-5 h-24" />
        ) : data.length === 0 ? (
          <Message
            icon={Megaphone}
            title="아직 공지가 없어요"
            description="새 소식이 생기면 여기에 모아 둘게요"
          />
        ) : (
          <ul className="divide-border-subtle divide-y">
            {data.map(notice => (
              <li key={notice.notice_id}>
                <Link
                  href={`/notices/${notice.notice_id}`}
                  className="hover:bg-surface-raised flex min-h-12 items-center gap-3 px-5 py-3 max-md:px-4"
                >
                  <LevelTag level={notice.level} />
                  <span className="min-w-0 flex-1 text-sm leading-[22px] font-medium break-words">
                    {notice.title}
                  </span>
                  <time
                    dateTime={notice.published_at}
                    className="text-text-tertiary text-xs tabular-nums"
                  >
                    {koreanDate(notice.published_at)}
                  </time>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}

export function NoticePage({ id }: { readonly id: string }) {
  const { data, error, refetch } = useNotices()
  const notice = data?.find(({ notice_id }) => notice_id === id)
  return (
    <div className="mx-auto flex max-w-[960px] flex-col gap-4">
      <PageTitle
        text={notice?.title ?? '공지'}
        parentHref="/notices"
        parentText="공지"
      />
      {notice ? (
        <article className="bg-card flex flex-col gap-3 rounded-lg border p-6 max-md:p-4">
          <div className="flex">
            <LevelTag level={notice.level} />
          </div>
          <h1 className="text-xl leading-7 font-semibold break-words">
            {notice.title}
          </h1>
          <time
            dateTime={notice.published_at}
            className="text-text-tertiary text-xs tabular-nums"
          >
            {koreanDate(notice.published_at)}
          </time>
          <p className="text-sm leading-6 break-words whitespace-pre-line">
            {notice.body}
          </p>
        </article>
      ) : error ? (
        <NoticeError error={error} onRetry={refetch} />
      ) : !data ? (
        <Skeleton className="h-40" />
      ) : (
        <Message
          as="h1"
          icon={Megaphone}
          title="공지를 찾지 못했어요"
          description="지웠거나 오래된 공지예요"
        />
      )}
      <Button asChild variant="secondary" className="w-fit">
        <Link href="/notices">목록으로</Link>
      </Button>
    </div>
  )
}

function NoticeError({
  error,
  onRetry,
}: {
  readonly error: unknown
  readonly onRetry: () => void
}) {
  return (
    <LoadError
      error={error}
      title="공지를 불러오지 못했어요"
      description="잠시 뒤 다시 시도해 주세요"
      onRetry={onRetry}
    />
  )
}
