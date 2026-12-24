'use client'
import { Check, Clock, LoaderCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import type { DailyQuota, Discovery, DiscoveryTarget } from '@/lib/types'
import { cn } from '@/lib/utils'

const INTRO = {
  KEYWORD: [
    ['AI가 후보를 골라요', '종목 이름만 보고 검색어 20개를 골라요'],
    ['실제 검색량을 모아요', '네이버 데이터랩에서 5년치를 받아요'],
    ['같이 움직였는지 계산해요', '우연히 맞은 결과는 걸러요'],
  ],
  KR_STOCK: [
    ['국내 전 종목을 살펴봐요', '코스피와 코스닥의 주식과 ETF·ETN이에요'],
    ['같이 움직였는지 계산해요', '우연히 맞은 결과는 걸러요'],
  ],
  US_STOCK: [
    ['AI가 후보를 골라요', '키워드만 보고 미국 종목 20개를 골라요'],
    ['실제 주가를 모아요', '아직 없는 종목은 5년치를 받아요'],
    ['같이 움직였는지 계산해요', '우연히 맞은 결과는 걸러요'],
  ],
} as const satisfies Record<
  DiscoveryTarget,
  readonly (readonly [string, string])[]
>

export function Intro({
  target,
  quota,
  pending,
  onStart,
}: {
  readonly target: DiscoveryTarget
  readonly quota: DailyQuota | undefined
  readonly pending: boolean
  readonly onStart: () => void
}) {
  const domestic = target === 'KR_STOCK'
  return (
    <section
      aria-label="찾는 방법"
      className="bg-card flex max-w-[560px] flex-col gap-5 rounded-lg border p-8 max-md:p-5"
    >
      <ol className="flex flex-col gap-5">
        {INTRO[target].map(([title, note], index) => (
          <li key={title} className="flex gap-3.5">
            <span className="bg-brand-subtle text-brand-text mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full text-[13px] font-semibold">
              {index + 1}
            </span>
            <div>
              <h2 className="text-sm leading-[22px] font-semibold">{title}</h2>
              <p className="text-text-secondary text-[13px] leading-5">
                {note}
              </p>
            </div>
          </li>
        ))}
      </ol>
      <p className="text-text-secondary text-[13px]">
        {domestic
          ? '지난 기간에 같이 움직였는지를 봐요. 앞으로의 주가를 예측하지 않아요.'
          : 'AI는 후보만 골라요. 관계는 실제 데이터로 판단해요.'}
      </p>
      <Button disabled={pending} onClick={onStart} className="max-md:h-11">
        {pending && (
          <LoaderCircle
            aria-hidden
            className="animate-spin motion-reduce:animate-none"
          />
        )}
        찾기 시작
      </Button>
      <p className="text-text-secondary text-center text-xs">
        {domestic ? '10초쯤 걸려요' : '30초쯤 걸려요'}
        {quota && ` · 오늘 ${quota.remaining}번 할 수 있어요`}
      </p>
    </section>
  )
}

const STAGES = ['SELECTING', 'COLLECTING', 'CALCULATING', 'DONE'] as const

/** 찾는 동안의 진행. 국내 종목은 고르고 모으는 단계가 없다. */
export function Progress({ discovery }: { readonly discovery: Discovery }) {
  const { target, stage, progress, candidate_count: count } = discovery
  const now = STAGES.indexOf(stage)
  const steps = [
    ...(target === 'KR_STOCK'
      ? []
      : [
          {
            at: 0,
            name: '후보 고르기',
            note: now > 0 ? `${count}개` : undefined,
          },
          {
            at: 1,
            name: target === 'KEYWORD' ? '검색량 모으기' : '주가 모으기',
            note:
              now === 1
                ? `${progress.done}/${progress.total}`
                : now > 1
                  ? `${count}개`
                  : undefined,
          },
        ]),
    { at: 2, name: '관계 계산하기', note: undefined },
  ]
  return (
    <section
      aria-label="찾는 중"
      aria-busy
      className="bg-card max-w-[560px] rounded-lg border p-8 max-md:p-5"
    >
      <ol className="flex flex-col gap-8">
        {steps.map(({ at, name, note }) => {
          const state = at < now ? 'done' : at === now ? 'now' : 'later'
          const Icon = { done: Check, now: LoaderCircle, later: Clock }[state]
          return (
            <li
              key={name}
              aria-current={state === 'now' ? 'step' : undefined}
              className="flex items-center gap-3 text-sm font-semibold"
            >
              <span
                className={cn(
                  'flex size-8 items-center justify-center rounded-full',
                  {
                    done: 'bg-success-subtle text-success',
                    now: 'bg-brand-subtle text-brand-text',
                    later: 'bg-surface-raised text-text-secondary',
                  }[state]
                )}
              >
                <Icon
                  aria-hidden
                  className={cn(
                    'size-4',
                    state === 'now' && 'animate-spin motion-reduce:animate-none'
                  )}
                />
              </span>
              <span
                className={cn(
                  'flex-1',
                  state === 'later' && 'text-text-secondary font-medium'
                )}
              >
                {name}
              </span>
              {note && (
                <span className="text-[13px] font-medium tabular-nums">
                  {note}
                </span>
              )}
            </li>
          )
        })}
      </ol>
      <p className="text-text-secondary mt-7 text-xs">
        다른 화면에 다녀와도 계속 찾아요
      </p>
    </section>
  )
}
