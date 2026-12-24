import { useMemo } from 'react'
import { usePathname, useSearchParams } from 'next/navigation'
import type { ChartLayout } from '@/components/chart/model'
import {
  detailQuery,
  parseDetailView,
  type DetailView,
} from '@/lib/detail-view'
import { useChartMode } from '@/lib/use-chart-mode'
import type { Interval } from '@/lib/types'

/** 주소에 담긴 상세 화면의 상태. 바꾸면 주소만 바뀌고 서버를 다시 부르지 않는다. */
export function useDetailView() {
  const path = usePathname()
  const params = useSearchParams()
  const text = params.toString()
  const view = useMemo(() => parseDetailView(new URLSearchParams(text)), [text])
  const [savedMode, saveMode] = useChartMode()
  if (!view) return null

  const update = (patch: Partial<DetailView>) =>
    window.history.replaceState(
      null,
      '',
      `${path}?${detailQuery({ ...view, ...patch })}`
    )
  const wanted = view.layout ?? savedMode
  const layout: ChartLayout =
    view.added.length === 0
      ? 'overlay'
      : wanted === 'list' && view.added.length < 2
        ? savedMode
        : wanted
  return {
    ...view,
    layout,
    update,
    setLayout: (next: ChartLayout) => {
      if (next !== 'list') saveMode(next)
      update({ layout: next })
    },
    // 일 보기로 바꾸면 최근 6개월을 먼저 보여 준다(화면 명세 6장).
    setInterval: (next: Interval) =>
      update({
        interval: next,
        ...(next === 'day' && view.interval !== 'day' && { period: '6m' }),
      }),
    link: () =>
      `${window.location.origin}${path}?${detailQuery({ ...view, layout })}`,
  }
}
