'use client'
import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import dynamic from 'next/dynamic'
import { useRouter } from 'next/navigation'
import { LoaderCircle, Plus, SearchX } from 'lucide-react'
import {
  CounterpartDialog,
  type Subject,
} from '@/components/card/counterpart-dialog'
import { useOpenSearch } from '@/components/card/collection-page'
import {
  DailyLimitDialog,
  SaveLimitDialog,
} from '@/components/card/limit-dialogs'
import type { ChartLine } from '@/components/chart/model'
import { PeriodControls } from '@/components/chart/period-controls'
import { usePeriod } from '@/components/chart/use-period'
import { LoadError } from '@/components/common/load-error'
import { Message } from '@/components/common/message'
import { PageTitle } from '@/components/layout/page-title'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/lib/api/client'
import {
  isCollecting,
  useCollect,
  useSeriesList,
  type AnySeries,
} from '@/lib/api/queries'
import { sourceText } from '@/lib/source'

const SeriesChart = dynamic(
  () =>
    import('@/components/chart/series-chart').then(
      module => module.SeriesChart
    ),
  { ssr: false, loading: () => <Skeleton className="h-[364px]" /> }
)

/** 저장 전 화면의 뼈대. 아직 모으지 않은 시계열이면 바로 모으기 시작한다. */
export function PreviewFrame({
  subject,
  icon,
  subtitle,
  conditions,
  metrics,
  toLine,
}: {
  /** 키를 아직 모르면 없다 */
  readonly subject: Omit<Subject, 'seriesKey'> & { readonly seriesKey?: string }
  readonly icon: ReactNode
  readonly subtitle: string
  readonly conditions?: ReactNode
  readonly metrics: (weekly: AnySeries) => ReactNode
  readonly toLine: (series: AnySeries) => ChartLine
}) {
  const router = useRouter()
  const openSearch = useOpenSearch()
  const view = usePeriod()
  const { seriesKey } = subject
  const keys = seriesKey ? [seriesKey] : []
  const [weekly] = useSeriesList(keys, 'week')
  const [chosen] = useSeriesList(keys, view.interval)
  const [saving, setSaving] = useState(false)

  const collect = useCollect('SAVE')
  const { mutate } = collect
  const asked = useRef<string>(undefined)
  const needed = weekly?.data?.state === 'NOT_COLLECTED'
  useEffect(() => {
    if (!needed || !seriesKey || asked.current === seriesKey) return
    asked.current = seriesKey
    mutate(seriesKey)
  }, [needed, seriesKey, mutate])
  const refused = collect.error instanceof ApiError ? collect.error : null

  const data = weekly?.data
  const line = useMemo(
    () => (chosen?.data ? [toLine(chosen.data)] : []),
    [chosen?.data, toLine]
  )
  const collection = subject.collection === 'STOCKS' ? '내 종목' : '내 키워드'
  const ready = data !== undefined && data.points.length > 0
  return (
    <div className="flex flex-col gap-5">
      <PageTitle text={subject.name} parentHref="/search" parentText="검색" />
      <header className="flex items-center gap-3.5">
        {icon}
        <div className="min-w-0 flex-1">
          <h1 className="truncate text-2xl leading-8 font-semibold">
            {subject.name}
          </h1>
          <p className="text-text-secondary mt-0.5 text-[13px] leading-5">
            {subtitle}
          </p>
        </div>
        {ready && (
          <div className="max-md:bg-background max-md:border-border-subtle max-md:fixed max-md:inset-x-0 max-md:bottom-[calc(56px+env(safe-area-inset-bottom))] max-md:z-20 max-md:border-t max-md:p-3">
            <Button
              onClick={() => setSaving(true)}
              className="max-md:h-11 max-md:w-full"
            >
              <Plus /> {collection}에 저장
            </Button>
          </div>
        )}
      </header>
      {conditions}
      {weekly?.isError ? (
        <Panel>
          <LoadError
            error={weekly.error}
            title="차트를 불러오지 못했어요"
            description="잠시 뒤 다시 시도해 주세요"
            onRetry={() => void weekly.refetch()}
          />
        </Panel>
      ) : !data ? (
        <Skeleton className="h-[480px] rounded-lg" />
      ) : ready ? (
        <>
          <div className="grid grid-cols-2 gap-4 max-md:gap-3 lg:auto-cols-fr lg:grid-flow-col lg:grid-cols-none">
            {metrics(data)}
          </div>
          <section className="bg-card flex flex-col gap-4 rounded-lg border p-6 max-md:p-4">
            <PeriodControls
              period={view.period}
              interval={view.interval}
              onPeriod={view.setPeriod}
              onInterval={view.setInterval}
            />
            {line.length > 0 ? (
              <SeriesChart
                lines={line}
                layout="overlay"
                range={view.range}
                bounds={view.bounds}
                onRangeChange={view.setDragged}
                label={`${subject.name}의 흐름`}
              />
            ) : (
              <Skeleton className="h-[364px]" />
            )}
            <p className="text-text-tertiary text-xs">{sourceText([data])}</p>
          </section>
        </>
      ) : isCollecting(data.state) && !refused ? (
        <Panel>
          <Message
            icon={LoaderCircle}
            spin
            title="5년치 데이터를 모으고 있어요"
            description="보통 1분 안에 끝나요. 다른 화면에 다녀와도 계속 모아요."
          />
        </Panel>
      ) : data.state === 'WAITING_QUOTA' ? (
        <Panel>
          <Message
            icon={LoaderCircle}
            tone="warning"
            title="모으려고 기다리고 있어요"
            description="지금은 모을 수 있는 양이 다 찼어요. 자리가 나면 알아서 모아요."
          />
        </Panel>
      ) : (
        <Panel>
          <NoData
            keyword={subject.collection === 'KEYWORDS'}
            refused={refused !== null}
            onSearch={openSearch}
          />
        </Panel>
      )}
      {saving && seriesKey && (
        <CounterpartDialog
          subject={{ ...subject, seriesKey }}
          allowSingle
          onClose={() => setSaving(false)}
          onSaved={card =>
            router.push(card.collection === 'STOCKS' ? '/stocks' : '/keywords')
          }
        />
      )}
      {refused?.code === 'DAILY_LIMIT_EXCEEDED' && (
        <DailyLimitDialog
          quota={refused.detail.quota}
          onClose={collect.reset}
        />
      )}
      {refused?.code === 'SAVE_LIMIT_EXCEEDED' && seriesKey && (
        <SaveLimitDialog keys={[seriesKey]} onClose={collect.reset} />
      )}
    </div>
  )
}

function NoData({
  keyword,
  refused,
  onSearch,
}: {
  readonly keyword: boolean
  readonly refused: boolean
  readonly onSearch: () => void
}) {
  const action = <Button onClick={onSearch}>키워드나 종목 검색하기</Button>
  if (refused)
    return (
      <Message
        icon={SearchX}
        tone="warning"
        title="아직 모으지 않은 데이터예요"
        description="지금은 새로 모을 수 없어요. 이미 모은 종목과 키워드는 계속 볼 수 있어요."
        action={action}
      />
    )
  return (
    <Message
      icon={SearchX}
      title={keyword ? '검색량이 너무 적어요' : '주가를 모으지 못했어요'}
      description={
        keyword
          ? '관심도를 계산할 만큼 검색되지 않은 말이에요. 더 널리 쓰는 말로 찾아 보세요.'
          : '잠시 뒤 다시 찾아 보세요. 다른 종목은 계속 볼 수 있어요.'
      }
      action={action}
    />
  )
}

function Panel({ children }: { readonly children: ReactNode }) {
  return <div className="bg-card rounded-lg border py-8">{children}</div>
}
