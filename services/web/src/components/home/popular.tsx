'use client'
import type { ReactNode } from 'react'
import Link from 'next/link'
import { KeywordIcon, StockIcon } from '@/components/common/entity-icon'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { queryString } from '@/lib/api/client'
import { usePopular, useSeriesSet } from '@/lib/api/queries'
import {
  describeConditions,
  formatPercent,
  marketName,
  providerName,
} from '@/lib/format'
import { isInterestKey } from '@/lib/series'
import { today } from '@/lib/period'
import type { InterestSeries } from '@/lib/types'
import { lastWeek, latest, SURGE } from '@/lib/weekly-changes'

const MAX_ROWS = 5

/** 요즘 많이 보는 것. 5명 이상이 저장한 것만 온다. 아직 없으면 자리를 차지하지 않는다. */
export function Popular() {
  const popular = usePopular()
  const saved = popular.data?.saved_this_week ?? []
  const keys = [
    ...new Set([
      ...saved.map(item => item.series_key).filter(isInterestKey),
      ...(popular.data?.keywords ?? []),
    ]),
  ]
  const series = useSeriesSet(keys, 'week')
  const interestOf = (key: string) =>
    series.data[keys.indexOf(key)] as InterestSeries | undefined
  const failed =
    popular.isError ||
    series.errors.some((error, index) => error && !series.data[index])
  const loading =
    popular.isPending || series.data.some(item => item === undefined)

  if (failed)
    return (
      <Section>
        <div className="bg-card text-text-secondary flex items-center justify-between gap-3 rounded-lg border p-4 text-sm">
          많이 보는 것을 불러오지 못했어요
          <Button
            variant="secondary"
            size="sm"
            onClick={() =>
              void (popular.isError ? popular.refetch() : series.refetch())
            }
          >
            다시 시도
          </Button>
        </div>
      </Section>
    )
  if (loading)
    return (
      <Section>
        {[0, 1].map(card => (
          <div
            key={card}
            aria-label="많이 보는 것을 불러오는 중"
            className="bg-card flex flex-col gap-3 rounded-lg border p-4"
          >
            {[0, 1, 2, 3].map(row => (
              <Skeleton key={row} className="h-11" />
            ))}
          </div>
        ))}
      </Section>
    )

  const week = lastWeek(today())
  const rising = (popular.data?.keywords ?? [])
    .map(key => ({
      series: interestOf(key),
      yoy: latest(interestOf(key)?.points, week)?.yoy_percent ?? 0,
    }))
    .filter(({ yoy }) => yoy >= SURGE)
    .sort((a, b) => b.yoy - a.yoy)
    .slice(0, MAX_ROWS)
  if (saved.length === 0 && rising.length === 0) return null

  return (
    <Section>
      {saved.length > 0 && (
        <Panel title="이번 주에 많이 저장했어요">
          {saved.map(({ series_key, stock }) =>
            stock ? (
              <Row
                key={series_key}
                href={`/preview/stock${queryString({ key: series_key, ticker: stock.ticker })}`}
                icon={<StockIcon name={stock.name} ticker={stock.ticker} />}
                name={stock.name}
                sub={`${stock.ticker} · ${marketName(stock.market)}`}
              />
            ) : (
              <KeywordRow key={series_key} series={interestOf(series_key)} />
            )
          )}
        </Panel>
      )}
      {rising.length > 0 && (
        <Panel title="관심이 부쩍 늘었어요">
          {rising.map(({ series, yoy }) => (
            <KeywordRow
              key={series?.series_key}
              series={series}
              trailing={`1년 전보다 ${formatPercent(yoy)}`}
            />
          ))}
        </Panel>
      )}
    </Section>
  )
}

function Section({ children }: { readonly children: ReactNode }) {
  return (
    <section aria-label="요즘 많이 보는 것" className="mt-7">
      <h2 className="text-lg leading-7 font-semibold">요즘 많이 보는 것</h2>
      <div className="mt-3 grid grid-cols-1 items-start gap-4 lg:grid-cols-2">
        {children}
      </div>
    </section>
  )
}

function Panel({
  title,
  children,
}: {
  readonly title: string
  readonly children: ReactNode
}) {
  return (
    <div className="bg-card rounded-lg border p-3">
      <h3 className="px-3 py-1 text-[13px] leading-5 font-semibold">{title}</h3>
      <ul className="mt-1 flex flex-col gap-1">{children}</ul>
    </div>
  )
}

/** 이름은 수집한 검색어다. 다른 사용자가 적은 표기는 오지 않는다. */
function KeywordRow({
  series,
  trailing,
}: {
  readonly series: InterestSeries | undefined
  readonly trailing?: string
}) {
  if (!series) return null
  const { provider, keyword, conditions = {} } = series
  return (
    <Row
      href={`/preview/keyword${queryString({ provider, keyword, ...conditions })}`}
      icon={<KeywordIcon />}
      name={keyword}
      sub={`${providerName(provider)} · ${describeConditions(conditions)}`}
      trailing={trailing}
    />
  )
}

function Row({
  href,
  icon,
  name,
  sub,
  trailing,
}: {
  readonly href: string
  readonly icon: ReactNode
  readonly name: string
  readonly sub: string
  readonly trailing?: string
}) {
  return (
    <li>
      <Link
        href={href}
        prefetch={false}
        className="hover:bg-surface-raised focus-visible:ring-ring flex min-h-[58px] items-center gap-3 rounded-md px-3 py-2 outline-none focus-visible:ring-2 focus-visible:ring-inset"
      >
        {icon}
        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-semibold">{name}</span>
          <span className="text-text-secondary block truncate text-xs leading-[18px]">
            {sub}
          </span>
        </span>
        {trailing && (
          <span className="text-text-secondary shrink-0 text-xs tabular-nums">
            {trailing}
          </span>
        )}
      </Link>
    </li>
  )
}
