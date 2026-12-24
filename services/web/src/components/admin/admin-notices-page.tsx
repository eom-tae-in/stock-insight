'use client'
import { useState } from 'react'
import { Megaphone } from 'lucide-react'
import { toast } from 'sonner'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { LevelTag } from '@/components/notices/level-tag'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogTitle,
} from '@/components/ui/dialog'
import { Field, Input, Textarea } from '@/components/ui/field'
import { Segmented } from '@/components/ui/segmented'
import { Skeleton } from '@/components/ui/skeleton'
import { useDeleteNotice, useNotices, useSaveNotice } from '@/lib/api/notices'
import { koreanDate } from '@/lib/format'
import type { Notice, NoticeDraft } from '@/lib/types'
import { ConfirmDialog } from './confirm-dialog'
import { Row, Rows, StateTag } from './rows'

const LEVELS = [
  { value: 'INFO', label: '안내' },
  { value: 'CAUTION', label: '주의' },
] as const

const EMPTY: NoticeDraft = { level: 'INFO', title: '', body: '', banner: false }

export function AdminNoticesPage() {
  const { data, error, refetch } = useNotices()
  const remove = useDeleteNotice()
  const [editing, setEditing] = useState<Notice | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Notice | null>(null)
  return (
    <>
      <Button className="self-end" onClick={() => setEditing('new')}>
        공지 쓰기
      </Button>
      {error ? (
        <LoadError
          error={error}
          title="공지를 불러오지 못했어요"
          description="잠시 뒤 다시 시도해 주세요"
          onRetry={refetch}
        />
      ) : !data ? (
        <Skeleton className="h-40" />
      ) : data.length === 0 ? (
        <Message icon={Megaphone} title="아직 공지가 없어요" />
      ) : (
        <Rows label="공지" columns={['제목', '구분', '올린 날', '배너']}>
          {data.map(notice => (
            <Row
              key={notice.notice_id}
              name={notice.title}
              cells={[
                { label: '구분', value: <LevelTag level={notice.level} /> },
                { label: '올린 날', value: koreanDate(notice.published_at) },
                {
                  label: '배너',
                  value: notice.banner ? (
                    <StateTag tone="success">떠 있음</StateTag>
                  ) : (
                    '없음'
                  ),
                },
              ]}
              action={
                <>
                  <Button
                    variant="secondary"
                    size="sm"
                    aria-label={`${notice.title} 고치기`}
                    onClick={() => setEditing(notice)}
                  >
                    고치기
                  </Button>
                  <Button
                    variant="danger"
                    size="sm"
                    aria-label={`${notice.title} 지우기`}
                    onClick={() => setDeleting(notice)}
                  >
                    지우기
                  </Button>
                </>
              }
            />
          ))}
        </Rows>
      )}
      {editing && (
        <NoticeForm
          notice={editing === 'new' ? undefined : editing}
          onClose={() => setEditing(null)}
        />
      )}
      {deleting && (
        <ConfirmDialog
          title="공지를 지울까요?"
          description={`${deleting.title}. 지난 공지에서도 사라지고 되돌릴 수 없어요.`}
          confirm="지우기"
          busy={remove.isPending}
          onConfirm={() =>
            remove.mutate(deleting.notice_id, {
              onSuccess: () => setDeleting(null),
              onError: () => toast.error('지우지 못했어요'),
            })
          }
          onClose={() => setDeleting(null)}
        />
      )}
    </>
  )
}

function NoticeForm({
  notice,
  onClose,
}: {
  readonly notice: Notice | undefined
  readonly onClose: () => void
}) {
  const save = useSaveNotice()
  const [draft, setDraft] = useState<NoticeDraft>(() =>
    notice
      ? {
          level: notice.level,
          title: notice.title,
          body: notice.body,
          banner: notice.banner,
        }
      : EMPTY
  )
  const ready = draft.title.trim() !== '' && draft.body.trim() !== ''
  return (
    <Dialog open onOpenChange={open => !open && !save.isPending && onClose()}>
      <DialogContent className="bg-card max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-[560px]">
        <DialogTitle className="leading-7">
          {notice ? '공지 고치기' : '공지 쓰기'}
        </DialogTitle>
        <DialogDescription className="sr-only">
          저장하면 모든 사용자에게 바로 보여요
        </DialogDescription>
        <form
          className="flex flex-col gap-4"
          onSubmit={event => {
            event.preventDefault()
            save.mutate(
              { id: notice?.notice_id, draft },
              {
                onSuccess: () => {
                  onClose()
                  toast.success(notice ? '공지를 고쳤어요' : '공지를 올렸어요')
                },
                onError: () =>
                  toast.error('저장하지 못했어요. 다시 시도해 주세요.'),
              }
            )
          }}
        >
          <Segmented
            label="구분"
            value={draft.level}
            onChange={level => setDraft({ ...draft, level })}
            options={LEVELS}
          />
          <Field label="제목">
            <Input
              value={draft.title}
              maxLength={100}
              onChange={event =>
                setDraft({ ...draft, title: event.target.value })
              }
            />
          </Field>
          <Field label="내용">
            <Textarea
              value={draft.body}
              maxLength={5000}
              rows={7}
              onChange={event =>
                setDraft({ ...draft, body: event.target.value })
              }
            />
          </Field>
          <label className="flex items-start gap-2.5 text-sm">
            <input
              type="checkbox"
              checked={draft.banner}
              onChange={event =>
                setDraft({ ...draft, banner: event.target.checked })
              }
              className="accent-primary mt-0.5 size-4"
            />
            <span>
              배너로 띄우기
              <span className="text-text-tertiary block text-xs leading-4">
                지금 떠 있는 배너는 내려가요
              </span>
            </span>
          </label>
          <DialogFooter>
            <DialogClose asChild>
              <Button variant="secondary" disabled={save.isPending}>
                취소
              </Button>
            </DialogClose>
            <Button type="submit" disabled={!ready || save.isPending}>
              {notice ? '저장' : '올리기'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
