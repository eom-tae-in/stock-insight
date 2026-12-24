'use client'
import { toast } from 'sonner'
import { LoadError } from '@/components/common/load-error'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  useDiscoveryBudget,
  useInterestStatus,
  usePriceStatus,
  useRecollect,
  type Area,
} from '@/lib/api/admin'
import { koreanTime, longDate, shortDate } from '@/lib/format'
import type { InterestStatuses, PriceStatuses, SourceState } from '@/lib/types'
import { Row, Rows, StateTag } from './rows'

const SOURCES = {
  KR: { name: '국내 주가', unit: '종목' },
  US: { name: '미국 주가', unit: '종목' },
  INDEX: { name: '시장 지수', unit: '개' },
  NAVER: { name: '네이버 관심도', unit: '개' },
  GOOGLE: { name: 'Google 관심도', unit: '개' },
} as const

const STATES = {
  OK: { tone: 'success', label: '정상' },
  LATE: { tone: 'warning', label: '갱신 지연' },
  BLOCKED: { tone: 'danger', label: '차단됨' },
  OFF: { tone: 'neutral', label: '꺼짐' },
} as const satisfies Record<SourceState, unknown>

type Status = PriceStatuses['items'][number] | InterestStatuses['items'][number]

export function StatusPage() {
  const prices = usePriceStatus()
  const interest = useInterestStatus()
  return (
    <>
      <Budgets interest={interest.data} />
      <Rows
        label="수집 상태"
        columns={['데이터', '상태', '마지막 데이터', '대상']}
      >
        {prices.data?.items.map(item => (
          <SourceRow key={item.source} area="prices" status={item} />
        ))}
        {interest.data?.items.map(item => (
          <SourceRow key={item.source} area="interest" status={item} />
        ))}
      </Rows>
      {(prices.isPending || interest.isPending) && (
        <Skeleton className="h-16" />
      )}
      {/* 한 서비스가 멈춰도 다른 서비스의 상태는 보인다. */}
      {prices.error && (
        <LoadError
          error={prices.error}
          title="주가 수집 상태를 불러오지 못했어요"
          description="market-data가 멈췄을 수 있어요"
          onRetry={prices.refetch}
        />
      )}
      {interest.error && (
        <LoadError
          error={interest.error}
          title="관심도 수집 상태를 불러오지 못했어요"
          description="trend-data가 멈췄을 수 있어요"
          onRetry={interest.refetch}
        />
      )}
    </>
  )
}

function SourceRow({
  area,
  status,
}: {
  readonly area: Area
  readonly status: Status
}) {
  const recollect = useRecollect()
  const { name, unit } = SOURCES[status.source]
  const { tone, label } = STATES[status.state]
  const blocked = status.state === 'BLOCKED'
  return (
    <Row
      name={name}
      cells={[
        {
          label: '상태',
          value: (
            <>
              <StateTag tone={tone}>{label}</StateTag>
              {status.blocked_until && (
                <span className="text-text-tertiary ml-2 text-xs">
                  {koreanTime(status.blocked_until)}까지
                </span>
              )}
            </>
          ),
        },
        {
          label: '마지막 데이터',
          value: status.data_through ? longDate(status.data_through) : '없음',
        },
        {
          label: '대상',
          value: `${status.series_count.toLocaleString()}${unit}${
            status.failed_count
              ? ` (실패 ${status.failed_count.toLocaleString()})`
              : ''
          }`,
        },
      ]}
      action={
        <Button
          variant="secondary"
          size="sm"
          aria-label={`${name} ${blocked ? '차단 해제' : '다시 수집'}`}
          disabled={status.state === 'OFF' || recollect.isPending}
          onClick={() =>
            recollect.mutate([{ area, source: status.source }], {
              onSuccess: () => toast.success(`${name} 수집을 다시 시작했어요`),
              onError: () => toast.error('다시 시작하지 못했어요'),
            })
          }
        >
          {blocked ? '차단 해제' : '다시 수집'}
        </Button>
      }
    />
  )
}

function Budgets({ interest }: { readonly interest?: InterestStatuses }) {
  const llm = useDiscoveryBudget()
  const of = (source: 'NAVER' | 'GOOGLE') =>
    interest?.items.find(item => item.source === source)?.budget
  const naver = of('NAVER')
  const google = of('GOOGLE')
  const count = (value: number) => value.toLocaleString()
  const dollars = (value: number) => `$${value.toFixed(2)}`
  return (
    <div className="grid gap-3 md:grid-cols-3">
      <Budget
        name="네이버 데이터랩"
        used={naver?.used}
        limit={naver?.limit}
        format={count}
        note={
          naver?.ends_on ? `${shortDate(naver.ends_on)}에 다시 채워져요` : ''
        }
      />
      <Budget
        name="SerpApi"
        used={google?.used}
        limit={google?.limit}
        format={count}
        note={
          google?.ends_on ? `${shortDate(google.ends_on)}에 다시 채워져요` : ''
        }
      />
      <Budget
        name="후보 추천 LLM"
        used={llm.data?.used_usd}
        limit={llm.data?.limit_usd}
        format={dollars}
        note="이번 달"
      />
    </div>
  )
}

function Budget({
  name,
  used,
  limit,
  format,
  note,
}: {
  readonly name: string
  readonly used: number | undefined
  readonly limit: number | undefined
  readonly format: (value: number) => string
  readonly note: string
}) {
  const known = used !== undefined && limit !== undefined
  const ratio = known && limit > 0 ? Math.min(used / limit, 1) : 0
  return (
    <section className="bg-card rounded-lg border p-4">
      <h2 className="text-[13px] leading-5 font-semibold">{name}</h2>
      <div
        role="meter"
        aria-label={`${name} 예산`}
        aria-valuemin={0}
        aria-valuemax={1}
        aria-valuenow={ratio}
        aria-valuetext={known ? `${format(used)} / ${format(limit)}` : '모름'}
        className="bg-surface-raised my-2.5 h-1.5 overflow-hidden rounded-full"
      >
        <div
          className={ratio >= 0.9 ? 'bg-warning h-full' : 'bg-primary h-full'}
          style={{ width: `${ratio * 100}%` }}
        />
      </div>
      <p className="text-text-secondary flex justify-between text-xs leading-4 tabular-nums">
        <span>
          {known ? `${format(used)} / ${format(limit)}` : '알 수 없음'}
        </span>
        <span className="text-text-tertiary">{note}</span>
      </p>
    </section>
  )
}
