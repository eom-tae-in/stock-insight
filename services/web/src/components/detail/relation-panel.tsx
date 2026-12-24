'use client'
import { useId, useState, type ReactNode } from 'react'
import { Switch } from 'radix-ui'
import { toast } from 'sonner'
import { ChevronDown } from 'lucide-react'
import { RelationSentence } from '@/components/card/relation-sentence'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/lib/api/client'
import {
  useEvidence,
  useEvidenceDefault,
  useSetEvidenceDefault,
} from '@/lib/api/queries'
import {
  describeCriteria,
  describeLag,
  describePhases,
  CONFIDENCE_NAMES,
} from '@/lib/evidence'
import { formatPercent, longDate } from '@/lib/format'
import { addDays, monthsBefore, today } from '@/lib/period'
import { seriesKind } from '@/lib/series'
import type { Evidence, EvidenceDefault, Pair, Relation } from '@/lib/types'
import { cn } from '@/lib/utils'

/** 관계 문장과 근거 보기. 근거의 조건을 바꿔도 위의 문장은 바뀌지 않는다. */
export function RelationPanel({
  pair,
  relation,
}: {
  readonly pair: Pair
  readonly relation: Relation
}) {
  const id = useId()
  const [open, setOpen] = useState(false)
  return (
    <section
      aria-label="관계"
      className="bg-card rounded-lg border px-5 py-3.5"
    >
      <div className="flex items-center gap-3 max-sm:flex-col max-sm:items-stretch max-sm:gap-1">
        <RelationSentence relation={relation} className="flex-1 text-sm" />
        <Button
          variant="ghost"
          size="sm"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => setOpen(!open)}
          className="text-text-secondary w-fit max-md:h-10"
        >
          {open ? '근거 접기' : '근거 보기'}
          <ChevronDown
            aria-hidden
            className={cn('transition-transform', open && 'rotate-180')}
          />
        </Button>
      </div>
      <div id={id} hidden={!open}>
        {open && <EvidenceLoader pair={pair} initialTo={relation.period.to} />}
      </div>
    </section>
  )
}

const SPANS = [
  { value: '6', label: '6개월' },
  { value: '12', label: '1년' },
  { value: '24', label: '2년' },
  { value: '60', label: '5년' },
] as const
type Span = (typeof SPANS)[number]['value']

/** 6개월로 정했어도 Google은 1년부터 계산할 수 있어 원래 기본값으로 연다. */
function initialSpan(
  saved: EvidenceDefault | null,
  weekly: boolean
): Span | null {
  const months = saved?.analysis_months
  if (!months || (weekly && months === 6)) return null
  return `${months}`
}

type EvidenceProps = { readonly pair: Pair; readonly initialTo: string }

/** 정해 둔 조건을 받은 뒤에 연다. 받지 못했으면 원래 기본값으로 연다. */
function EvidenceLoader(props: EvidenceProps) {
  const saved = useEvidenceDefault()
  if (saved.isPending) return <Skeleton className="mt-4 h-56" />
  return <EvidenceView {...props} initial={saved.data ?? null} />
}

function EvidenceView({
  pair,
  initialTo,
  initial,
}: EvidenceProps & { readonly initial: EvidenceDefault | null }) {
  // 고르지 않으면 카드 판정과 같은 기본 기간이다. 네이버는 1년, Google은 2년(ADR-0011).
  const weekly = seriesKind(pair.interest_series_key) === 'google'
  const [span, setSpan] = useState<Span | null>(() =>
    initialSpan(initial, weekly)
  )
  const [basis, setBasis] = useState<Evidence['return_basis']>(
    initial?.return_basis ?? 'EXCESS'
  )
  const oldest = monthsBefore(today(), 60)
  // 여섯 달은 181일일 때도 있어 최소 기간인 183일에 맞춘다.
  const start =
    span === '6'
      ? addDays(initialTo, -182)
      : span && monthsBefore(initialTo, Number(span))
  const evidence = useEvidence(pair, {
    return_basis: basis,
    ...(start && { from: start < oldest ? oldest : start, to: initialTo }),
  })
  const tooShort =
    evidence.error instanceof ApiError &&
    evidence.error.code === 'PERIOD_TOO_SHORT'
  const { data } = evidence

  return (
    <div className="border-border-subtle mt-2 border-t pt-4 pb-1">
      <div className="grid gap-x-8 gap-y-6 lg:grid-cols-3">
        {data ? (
          <Numbers evidence={data} stale={evidence.isPlaceholderData} />
        ) : evidence.isError && !tooShort ? (
          <p
            role="alert"
            className="text-text-secondary py-6 text-sm lg:col-span-2"
          >
            근거를 불러오지 못했어요.{' '}
            <button
              type="button"
              className="text-brand-text underline"
              onClick={() => void evidence.refetch()}
            >
              다시 시도
            </button>
          </p>
        ) : tooShort ? (
          <p className="text-text-secondary py-6 text-sm lg:col-span-2">
            기간을 바꾸면 근거를 보여 드려요
          </p>
        ) : (
          <Skeleton className="h-56 lg:col-span-2" />
        )}
        <div className="flex flex-col gap-3">
          <h3 className="text-sm font-semibold">조건 바꾸기</h3>
          <Choice label="분석 기간">
            <Segmented
              label="분석 기간"
              value={span ?? (weekly ? '24' : '12')}
              onChange={setSpan}
              options={SPANS}
              className="w-full [&>*]:flex-1"
            />
            {tooShort && (
              <p role="alert" className="text-danger text-xs leading-4">
                {weekly
                  ? 'Google 관심도는 1년 이상으로 골라 주세요'
                  : '6개월 이상으로 골라 주세요'}
              </p>
            )}
          </Choice>
          <Choice label="수익률 기준">
            <Segmented
              label="수익률 기준"
              value={basis}
              onChange={setBasis}
              options={[
                { value: 'EXCESS', label: '시장 대비' },
                { value: 'ABSOLUTE', label: '절대' },
              ]}
              className="w-full [&>*]:flex-1"
            />
          </Choice>
          <DefaultSwitch span={span} basis={basis} disabled={tooShort} />
          <p className="text-text-tertiary text-xs leading-4">
            여기서 바꿔도 카드의 문장은 그대로예요
          </p>
        </div>
      </div>
      <p className="text-text-tertiary mt-5 text-xs">
        지난 기간의 기록이에요. 앞으로의 주가를 예측하지 않아요.
      </p>
    </div>
  )
}

/** 지금 조건이 정해 둔 것과 같으면 켜져 있다. 조건을 바꾸면 꺼진 것으로 보인다. */
function DefaultSwitch({
  span,
  basis,
  disabled,
}: {
  readonly span: Span | null
  readonly basis: Evidence['return_basis']
  readonly disabled: boolean
}) {
  const id = useId()
  const saved = useEvidenceDefault()
  const change = useSetEvidenceDefault()
  const months = span
    ? (Number(span) as EvidenceDefault['analysis_months'])
    : undefined
  const checked =
    saved.data?.return_basis === basis && saved.data.analysis_months === months
  return (
    <div className="flex min-h-9 items-center justify-between gap-3">
      <label htmlFor={id} className="text-[13px] font-medium">
        이 설정을 기본으로
      </label>
      <Switch.Root
        id={id}
        checked={checked}
        disabled={disabled || saved.isError || change.isPending}
        onCheckedChange={next =>
          change.mutate(
            next
              ? {
                  return_basis: basis,
                  ...(months && { analysis_months: months }),
                }
              : null,
            { onError: () => toast.error('설정을 저장하지 못했어요') }
          )
        }
        className="bg-border-strong data-[state=checked]:bg-primary focus-visible:ring-ring relative h-6 w-10 shrink-0 rounded-full transition-colors outline-none focus-visible:ring-2 focus-visible:ring-offset-2 disabled:opacity-40"
      >
        <Switch.Thumb className="block size-5 translate-x-0.5 rounded-full bg-white transition-transform data-[state=checked]:translate-x-[18px] motion-reduce:transition-none" />
      </Switch.Root>
    </div>
  )
}

function Choice({
  label,
  children,
}: {
  readonly label: string
  readonly children: ReactNode
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-text-secondary text-xs">{label}</p>
      {children}
    </div>
  )
}

function Numbers({
  evidence,
  stale,
}: {
  readonly evidence: Evidence
  readonly stale: boolean
}) {
  const { relation, surge, trend, cycle } = evidence
  const excess = evidence.return_basis === 'EXCESS'
  const known = relation.correlation !== null
  return (
    <>
      <Group title="판정 근거" stale={stale}>
        <Row name="상관" value={relation.correlation?.toFixed(2)} />
        <Row name="시차" value={describeLag(relation.lag_weeks)} />
        <Row
          name="분석 기간"
          value={`${longDate(relation.period.from)} ~ ${longDate(relation.period.to)}`}
        />
        <Row name="표본" value={`${Math.round(evidence.sample_weeks)}주`} />
        <Row
          name="신뢰도"
          value={known ? CONFIDENCE_NAMES[evidence.confidence] : null}
        />
        <Row name="기준" value={describeCriteria(evidence)} />
      </Group>
      <div className="flex flex-col gap-5">
        <Group
          title="관심도가 급증한 뒤 1주"
          period={surge.period}
          stale={stale}
        >
          <Row
            name={excess ? '시장보다 더 오른 폭' : '오른 폭'}
            value={
              surge.enough && surge.average_return_percent !== null
                ? formatPercent(surge.average_return_percent)
                : null
            }
          />
          <Row
            name={excess ? '시장보다 더 오른 비율' : '오른 비율'}
            value={
              surge.enough && surge.win_rate_percent !== null
                ? `${Math.round(surge.win_rate_percent)}%`
                : null
            }
          />
          <Row
            name="횟수"
            value={`${surge.count}번${surge.enough ? '' : ' · 횟수 부족'}`}
          />
        </Group>
        <Group title="긴 흐름 (참고)" period={cycle.period} stale={stale}>
          <Row
            name="추세가 같이 움직인 정도"
            value={trend.correlation?.toFixed(2)}
          />
          <Row
            name="오르내림이 같았던 주"
            value={
              cycle.match_percent === null
                ? null
                : `${Math.round(cycle.match_percent)}%`
            }
          />
          <Row
            name="지금"
            value={describePhases(cycle.interest_phase, cycle.price_phase)}
          />
        </Group>
      </div>
    </>
  )
}

function Group({
  title,
  period,
  stale,
  children,
}: {
  readonly title: string
  readonly period?: { readonly from: string; readonly to: string }
  readonly stale: boolean
  readonly children: ReactNode
}) {
  return (
    <div className={cn('transition-opacity', stale && 'opacity-50')}>
      <h3 className="flex items-baseline gap-2 text-sm font-semibold">
        {title}
        {period && (
          <span className="text-text-tertiary text-xs font-normal">
            {longDate(period.from).slice(0, 7)} ~{' '}
            {longDate(period.to).slice(0, 7)}
          </span>
        )}
      </h3>
      <dl className="mt-1.5">{children}</dl>
    </div>
  )
}

function Row({
  name,
  value,
}: {
  readonly name: string
  readonly value: string | null | undefined
}) {
  return (
    <div className="flex min-h-9 items-center justify-between gap-3 text-[13px] leading-5">
      <dt className="text-text-secondary">{name}</dt>
      <dd className="text-right font-semibold tabular-nums">{value ?? '—'}</dd>
    </div>
  )
}
