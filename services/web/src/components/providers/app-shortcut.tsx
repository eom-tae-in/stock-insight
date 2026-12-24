'use client'
import { useEffect } from 'react'
import { watchInstall } from '@/lib/install'

/** 홈 화면에 더할 수 있게 하고, 연결이 끊겼을 때의 화면을 준비한다. */
export function AppShortcut() {
  useEffect(() => {
    if (process.env.NODE_ENV === 'production')
      navigator.serviceWorker
        ?.register('/sw.js')
        .catch((error: unknown) =>
          console.error('서비스 워커를 등록하지 못했다', error)
        )
    return watchInstall()
  }, [])
  return null
}
