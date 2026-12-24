import { useCallback, useState } from 'react'

/** 한 번이라도 화면 가까이 왔는지. 카드가 많아도 보이는 것부터 차트를 받는다. */
export function useInView(margin = '300px') {
  const [seen, setSeen] = useState(false)
  const ref = useCallback(
    (element: HTMLElement | null) => {
      if (!element) return
      const observer = new IntersectionObserver(
        entries => {
          if (!entries.some(entry => entry.isIntersecting)) return
          setSeen(true)
          observer.disconnect()
        },
        { rootMargin: margin }
      )
      observer.observe(element)
      return () => observer.disconnect()
    },
    [margin]
  )
  return { ref, seen }
}
