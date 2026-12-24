'use client'
import { useState } from 'react'
import { UserRound } from 'lucide-react'
import { toast } from 'sonner'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { SearchField } from '@/components/search/search-field'
import { useDebounced } from '@/components/search/use-debounced'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { PROVIDER_NAMES } from '@/lib/account'
import { useAccounts, useCardCounts, useSetSuspension } from '@/lib/api/admin'
import { koreanDate } from '@/lib/format'
import type { AdminAccount } from '@/lib/types'
import { ConfirmDialog } from './confirm-dialog'
import { Row, Rows, StateTag } from './rows'

/** 이메일이 없으면 번호의 끝부분으로 구분한다. 앞부분은 가입한 때라서 서로 비슷하다. */
const nameOf = (account: AdminAccount) =>
  account.email ?? `사용자 ${account.user_id.slice(-8)}`

export function UsersPage() {
  const [text, setText] = useState('')
  const q = useDebounced(text.trim(), 250)
  const accounts = useAccounts(q)
  const counts = useCardCounts(accounts.data)
  const suspension = useSetSuspension()
  const [target, setTarget] = useState<AdminAccount | null>(null)

  const change = (account: AdminAccount, suspended: boolean) =>
    suspension.mutate(
      { id: account.user_id, suspended },
      {
        onSuccess: () => {
          setTarget(null)
          toast.success(
            suspended
              ? `${nameOf(account)} 님을 정지했어요`
              : `${nameOf(account)} 님의 정지를 풀었어요`
          )
        },
        onError: () => toast.error('바꾸지 못했어요. 다시 시도해 주세요.'),
      }
    )

  return (
    <>
      <SearchField
        aria-label="사용자 찾기"
        placeholder="이메일이나 사용자 번호"
        value={text}
        onChange={event => setText(event.target.value)}
        className="w-full max-w-[360px] max-md:max-w-none"
      />
      {accounts.error ? (
        <LoadError
          error={accounts.error}
          title="사용자를 불러오지 못했어요"
          description="잠시 뒤 다시 시도해 주세요"
          onRetry={accounts.refetch}
        />
      ) : !accounts.data ? (
        <Skeleton className="h-40" />
      ) : accounts.data.length === 0 ? (
        <Message
          icon={UserRound}
          title="찾는 사용자가 없어요"
          description="이메일이나 사용자 번호의 일부로 찾을 수 있어요"
        />
      ) : (
        <>
          <Rows
            label="사용자"
            columns={['사용자', '로그인', '카드', '마지막 접속', '상태']}
          >
            {accounts.data.map(account => (
              <Row
                key={account.user_id}
                name={<span className="break-all">{nameOf(account)}</span>}
                cells={[
                  { label: '로그인', value: PROVIDER_NAMES[account.provider] },
                  {
                    label: '카드',
                    value: counts.data
                      ? `${counts.data.get(account.user_id) ?? 0}개`
                      : '모름',
                  },
                  {
                    label: '마지막 접속',
                    value: account.last_seen_at
                      ? koreanDate(account.last_seen_at)
                      : '모름',
                  },
                  {
                    label: '상태',
                    value: account.suspended_at ? (
                      <StateTag tone="danger">정지</StateTag>
                    ) : (
                      <StateTag tone="success">
                        {account.admin ? '관리자' : '정상'}
                      </StateTag>
                    ),
                  },
                ]}
                action={
                  account.admin ? null : (
                    <Button
                      variant="secondary"
                      size="sm"
                      aria-label={`${nameOf(account)} ${account.suspended_at ? '정지 풀기' : '정지'}`}
                      disabled={suspension.isPending}
                      onClick={() =>
                        account.suspended_at
                          ? change(account, false)
                          : setTarget(account)
                      }
                    >
                      {account.suspended_at ? '정지 풀기' : '정지'}
                    </Button>
                  )
                }
              />
            ))}
          </Rows>
          {accounts.data.length === 50 && (
            <p className="text-text-tertiary text-xs">
              최근에 접속한 50명만 보여요. 더 찾으려면 검색해 주세요.
            </p>
          )}
        </>
      )}
      {target && (
        <ConfirmDialog
          title={`${nameOf(target)} 님을 정지할까요?`}
          description="바로 로그아웃되고 다시 로그인할 수 없어요. 카드는 지우지 않아요."
          confirm="정지"
          busy={suspension.isPending}
          onConfirm={() => change(target, true)}
          onClose={() => setTarget(null)}
        />
      )}
    </>
  )
}
