'use client'
import { useCards, useSeriesSet } from '@/lib/api/queries'
import { today } from '@/lib/period'
import type { InterestSeries, PriceSeries } from '@/lib/types'
import {
  findChanges,
  lastWeek,
  latest,
  SURGE,
  type Change,
} from '@/lib/weekly-changes'

/** 내 카드의 이번 주 변화. 주가는 관심이 급등한 키워드의 짝만 받아 요청을 줄인다. */
export function useWeeklyChanges() {
  const week = lastWeek(today())
  const stocks = useCards('STOCKS')
  const keywords = useCards('KEYWORDS')
  const cards =
    stocks.data && keywords.data
      ? [...stocks.data, ...keywords.data]
      : undefined

  const interestKeys = [
    ...new Set((cards ?? []).flatMap(card => card.keyword?.series_key ?? [])),
  ]
  const interests = useSeriesSet(interestKeys, 'week')
  const interestOf = (key: string) =>
    interests.data[interestKeys.indexOf(key)] as InterestSeries | undefined
  const surged = (key: string) =>
    (latest(interestOf(key)?.points, week)?.yoy_percent ?? 0) >= SURGE

  const interestReady = interests.data.every(series => series !== undefined)
  const priceKeys = interestReady
    ? [
        ...new Set(
          (cards ?? []).flatMap(({ keyword, stock }) =>
            keyword && stock && surged(keyword.series_key)
              ? stock.series_key
              : []
          )
        ),
      ]
    : []
  const prices = useSeriesSet(priceKeys, 'week')
  const priceOf = (key: string) =>
    prices.data[priceKeys.indexOf(key)] as PriceSeries | undefined

  const missing = (set: typeof interests) =>
    set.errors.find((error, index) => error && !set.data[index])
  const error =
    (!cards && (stocks.error ?? keywords.error)) ||
    missing(interests) ||
    missing(prices) ||
    null
  const ready =
    cards && interestReady && prices.data.every(series => series !== undefined)
  const changes: Change[] | undefined = ready
    ? findChanges(cards, interestOf, priceOf, week)
    : undefined
  return {
    cards,
    week,
    changes,
    error,
    refetch: () => {
      if (stocks.isError) void stocks.refetch()
      if (keywords.isError) void keywords.refetch()
      void interests.refetch()
    },
  }
}
