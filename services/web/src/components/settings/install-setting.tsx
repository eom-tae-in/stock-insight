'use client'
import { useSyncExternalStore } from 'react'
import { Button } from '@/components/ui/button'
import { install, installWay, subscribeInstall } from '@/lib/install'
import { Setting } from './setting'

/** 이 브라우저로 홈 화면에 더할 수 있을 때만 보인다. */
export function InstallSetting() {
  const way = useSyncExternalStore(subscribeInstall, installWay, () => null)
  if (!way) return null
  return (
    <Setting
      title="홈 화면에 추가"
      description={
        way === 'IOS'
          ? '브라우저의 공유 버튼을 누르고 "홈 화면에 추가"를 고르면 앱처럼 열 수 있어요'
          : '주소를 치지 않고 앱처럼 열 수 있어요'
      }
    >
      {way === 'PROMPT' && (
        <Button variant="secondary" onClick={() => void install()}>
          추가하기
        </Button>
      )}
    </Setting>
  )
}
