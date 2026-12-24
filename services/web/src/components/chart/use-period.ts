import { useMemo, useState } from 'react'
import { periodRange, type Period } from '@/lib/period'
import type { Interval } from '@/lib/types'
import type { DateRange } from './model'

/** 기간과 보기 단위. 일 보기로 바꾸면 최근 6개월을 먼저 보여 준다(화면 명세 6장). */
export function usePeriod(initial: Period = '5y') {
  const [period, setPeriod] = useState<Period>(initial)
  const [interval, setInterval] = useState<Interval>('week')
  // 끌거나 확대한 구간. 기간 버튼을 누르면 다시 그 기간으로 돌아간다.
  const [dragged, setDragged] = useState<DateRange | null>(null)
  const bounds = useMemo(() => periodRange('5y'), [])
  const range = useMemo(() => dragged ?? periodRange(period), [dragged, period])
  return {
    period: dragged ?? period,
    interval,
    range,
    bounds,
    setPeriod: (next: Period) => {
      setDragged(null)
      setPeriod(next)
    },
    setInterval: (next: Interval) => {
      setInterval(next)
      if (next === 'day' && interval !== 'day') {
        setDragged(null)
        setPeriod('6m')
      }
    },
    setDragged,
  }
}
