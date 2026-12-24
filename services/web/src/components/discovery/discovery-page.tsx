'use client'
import { useState } from 'react'
import { useSearchParams } from 'next/navigation'
import { CircleAlert, Clock, SearchX } from 'lucide-react'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { PageTitle } from '@/components/layout/page-title'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/lib/api/client'
import {
  useCards,
  useDiscovery,
  useSeriesSet,
  useStartDiscovery,
  useUsage,
} from '@/lib/api/queries'
import { detailHref } from '@/lib/detail-view'
import { josa } from '@/lib/josa'
import { isInterestKey } from '@/lib/series'
import type { Collection, DiscoveryTarget, Usage } from '@/lib/types'
import { Results } from './results'
import { Intro, Progress } from './steps'

export function DiscoveryPage({
  collection,
}: {
  readonly collection: Collection
}) {
  const base = useSearchParams().get('key')
  if (!base || isInterestKey(base) !== (collection === 'KEYWORDS'))
    return (
      <Panel>
        <Message
          icon={SearchX}
          title="주소가 올바르지 않아요"
          description="카드에서 다시 열어 주세요"
        />
      </Panel>
    )
  return <Page key={base} collection={collection} base={base} />
}

function Page({
  collection,
  base,
}: {
  readonly collection: Collection
  readonly base: string
}) {
  const stocks = collection === 'STOCKS'
  const [target, setTarget] = useState<DiscoveryTarget>(
    stocks ? 'KEYWORD' : 'KR_STOCK'
  )
  const name = useBaseName(collection, base)
  const other = stocks ? '키워드' : '종목'
  return (
    <div className="flex flex-col gap-5">
      <PageTitle
        text="찾기"
        parentHref={detailHref(collection, base)}
        parentText={name}
      />
      <header>
        <h1 className="text-2xl leading-8 font-semibold">
          관계 높은 {other} 찾기
        </h1>
        <p className="text-text-secondary mt-1 min-h-[22px] text-sm">
          {name &&
            `${josa(name, '과', '와')} 같이 움직인 ${josa(other, '을', '를')} 찾아요`}
        </p>
      </header>
      {!stocks && (
        <Segmented<DiscoveryTarget>
          label="찾을 곳"
          value={target}
          onChange={setTarget}
          options={[
            { value: 'KR_STOCK', label: '국내 종목' },
            { value: 'US_STOCK', label: '미국 종목' },
          ]}
          className="bg-card border"
        />
      )}
      <Search key={target} base={base} target={target} name={name ?? ''} />
    </div>
  )
}

const USAGE = {
  KEYWORD: 'keyword_discoveries',
  KR_STOCK: 'kr_stock_discoveries',
  US_STOCK: 'us_stock_discoveries',
} as const satisfies Record<DiscoveryTarget, keyof Usage['daily']>

function Search({
  base,
  target,
  name,
}: {
  readonly base: string
  readonly target: DiscoveryTarget
  readonly name: string
}) {
  const discovery = useDiscovery(base, target)
  const usage = useUsage()
  const start = useStartDiscovery(base, target)
  const quota = usage.data?.daily[USAGE[target]]
  const { data } = discovery

  if (discovery.isError && data === undefined)
    return (
      <Panel>
        <LoadError
          error={discovery.error}
          title="찾기를 불러오지 못했어요"
          description="잠시 뒤 다시 시도해 주세요"
          onRetry={() => void discovery.refetch()}
        />
      </Panel>
    )
  if (data === undefined || usage.isPending)
    return <Skeleton className="h-[360px] max-w-[560px] rounded-lg" />

  if (data?.state === 'SUCCEEDED')
    return <Results discovery={data} name={name} />
  if (data?.state === 'RUNNING') return <Progress discovery={data} />
  if (data?.state === 'WAITING_QUOTA')
    return (
      <Panel>
        <Message
          icon={Clock}
          tone="warning"
          title="이번 달에 찾을 수 있는 양이 다 찼어요"
          description="자리가 나면 이어서 찾아요. 다시 시작하지 않아도 돼요."
        />
      </Panel>
    )

  const limited =
    quota?.remaining === 0 ||
    (start.error instanceof ApiError &&
      start.error.code === 'DAILY_LIMIT_EXCEEDED')
  if (limited)
    return (
      <Panel>
        <Message
          icon={Clock}
          title={`오늘 찾을 수 있는 ${quota ? `${quota.limit}번을` : '횟수를'} 다 썼어요`}
          description="내일 0시부터 다시 찾을 수 있어요. 지난 결과는 계속 볼 수 있어요."
        />
      </Panel>
    )
  const retry = (
    <Button
      variant="secondary"
      disabled={start.isPending}
      onClick={() => start.mutate()}
    >
      다시 시도
    </Button>
  )
  // 시작하지 못한 것은 횟수를 되돌려 받지만, 시작한 뒤 멈춘 것은 쓴 것이다.
  if (start.isError)
    return (
      <Panel>
        <Message
          icon={CircleAlert}
          tone="warning"
          title="지금은 찾기를 시작할 수 없어요"
          description="오늘 횟수에서 빼지 않았어요. 잠시 뒤 다시 시도해 주세요."
          action={retry}
        />
      </Panel>
    )
  if (data?.state === 'FAILED')
    return (
      <Panel>
        <Message
          icon={CircleAlert}
          tone="warning"
          title={
            data.stage === 'COLLECTING'
              ? target === 'KEYWORD'
                ? '검색량을 모으다 멈췄어요'
                : '주가를 모으다 멈췄어요'
              : '찾다가 멈췄어요'
          }
          description={`잠시 뒤 다시 시도해 주세요.${quota ? ` 오늘 ${quota.remaining}번 더 할 수 있어요.` : ''}`}
          action={retry}
        />
      </Panel>
    )
  return (
    <Intro
      target={target}
      quota={quota}
      pending={start.isPending}
      onStart={() => start.mutate()}
    />
  )
}

/** 저장한 카드에서는 사용자가 적은 이름을, 아니면 시계열의 이름을 쓴다. */
function useBaseName(collection: Collection, base: string) {
  const cards = useCards(collection)
  const [series] = useSeriesSet([base], 'week').data
  for (const { stock, keyword } of cards.data ?? []) {
    if (stock?.series_key === base) return stock.name
    if (keyword?.series_key === base) return keyword.label
  }
  if (!cards.isSuccess || !series) return undefined
  return 'provider' in series ? series.keyword : series.name
}

function Panel({ children }: { readonly children: React.ReactNode }) {
  return <section className="bg-card rounded-lg border">{children}</section>
}
