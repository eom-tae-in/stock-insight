'use client'
import { Check } from 'lucide-react'
import { toast } from 'sonner'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  useFailures,
  useRecollect,
  type Failure,
  type Recollection,
} from '@/lib/api/admin'
import { koreanTime } from '@/lib/format'
import { Row, Rows } from './rows'

type Source = 'US' | 'INDEX' | 'NAVER' | 'GOOGLE'
const NAMES: Readonly<Record<Source, string>> = {
  US: '미국',
  INDEX: '지수',
  NAVER: '네이버',
  GOOGLE: 'Google',
}

function sourceOf(key: string): Source {
  if (key.startsWith('naver|')) return 'NAVER'
  if (key.startsWith('google|')) return 'GOOGLE'
  return key.startsWith('INDEX|') ? 'INDEX' : 'US'
}

const request = (failure: Failure): Recollection => {
  const source = sourceOf(failure.series_key)
  return {
    area: source === 'NAVER' || source === 'GOOGLE' ? 'interest' : 'prices',
    source,
    series_keys: [failure.series_key],
  }
}

/** 같은 공급원의 것을 한 요청으로 모은다. */
function together(failures: readonly Failure[]): Recollection[] {
  const groups = new Map<string, Recollection>()
  for (const next of failures.map(request)) {
    const group = groups.get(next.source)
    groups.set(next.source, {
      ...next,
      series_keys: [...(group?.series_keys ?? []), ...(next.series_keys ?? [])],
    })
  }
  return [...groups.values()]
}

export function FailuresPage() {
  const prices = useFailures('prices')
  const interest = useFailures('interest')
  const recollect = useRecollect()
  const failures = [...(prices.data ?? []), ...(interest.data ?? [])]
  const error = prices.error ?? interest.error
  const retry = (requests: readonly Recollection[]) =>
    recollect.mutate(requests, {
      onSuccess: () => toast.success('다시 받을 줄에 넣었어요'),
      onError: () => toast.error('다시 시도하지 못했어요'),
    })

  if (prices.isPending || interest.isPending)
    return <Skeleton className="h-40" />
  return (
    <>
      {failures.length > 0 && (
        <>
          <div className="flex items-center justify-between">
            <h2 className="text-base font-semibold">
              실패 {failures.length}건
            </h2>
            <Button
              variant="secondary"
              disabled={recollect.isPending}
              onClick={() => retry(together(failures))}
            >
              모두 다시 시도
            </Button>
          </div>
          <Rows
            label="실패 목록"
            columns={['대상', '이유', '시도', '마지막 시도']}
          >
            {failures.map(failure => {
              const name = `${NAMES[sourceOf(failure.series_key)]} · ${failure.name}`
              return (
                <Row
                  key={failure.series_key}
                  name={name}
                  cells={[
                    {
                      label: '이유',
                      value: failure.reason,
                      className: 'max-w-[360px] break-words',
                    },
                    {
                      label: '시도',
                      value: `${failure.attempts}번${failure.next_attempt_at ? '' : ' (멈춤)'}`,
                    },
                    {
                      label: '마지막 시도',
                      value: failure.last_failed_at
                        ? koreanTime(failure.last_failed_at)
                        : '모름',
                    },
                  ]}
                  action={
                    <Button
                      variant="secondary"
                      size="sm"
                      aria-label={`${name} 다시 시도`}
                      disabled={recollect.isPending}
                      onClick={() => retry([request(failure)])}
                    >
                      다시 시도
                    </Button>
                  }
                />
              )
            })}
          </Rows>
        </>
      )}
      {error ? (
        <LoadError
          error={error}
          title="실패 목록을 다 불러오지 못했어요"
          description="멈춘 서비스가 있을 수 있어요"
          onRetry={() => {
            void prices.refetch()
            void interest.refetch()
          }}
        />
      ) : (
        failures.length === 0 && (
          <div className="bg-card rounded-lg border">
            <Message
              icon={Check}
              title="실패한 수집이 없어요"
              description="마지막 수집이 모두 잘 끝났어요"
            />
          </div>
        )
      )}
    </>
  )
}
