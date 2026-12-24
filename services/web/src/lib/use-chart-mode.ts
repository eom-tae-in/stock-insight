import { useSyncExternalStore } from 'react'

const KEY = 'chart-mode'
const EVENT = 'chart-mode-change'
export type ChartMode = 'overlay' | 'split'

function read(): ChartMode {
  try {
    return localStorage.getItem(KEY) === 'split' ? 'split' : 'overlay'
  } catch {
    return 'overlay' // 저장소를 막은 브라우저
  }
}

/** 겹쳐 보기와 나눠 보기. 마지막 선택을 이 브라우저에 기억한다. */
export function useChartMode() {
  const mode = useSyncExternalStore<ChartMode>(
    notify => {
      window.addEventListener(EVENT, notify)
      window.addEventListener('storage', notify)
      return () => {
        window.removeEventListener(EVENT, notify)
        window.removeEventListener('storage', notify)
      }
    },
    read,
    () => 'overlay'
  )
  const setMode = (next: ChartMode) => {
    try {
      localStorage.setItem(KEY, next)
    } catch {
      return
    }
    window.dispatchEvent(new Event(EVENT))
  }
  return [mode, setMode] as const
}
