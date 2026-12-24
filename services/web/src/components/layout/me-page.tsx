'use client'
import { useSyncExternalStore } from 'react'
import { LogOut } from 'lucide-react'
import { useTheme } from 'next-themes'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { Avatar } from './app-shell'
import { PageTitle } from './page-title'

const THEMES = [
  { value: 'system', label: '기기 설정' },
  { value: 'light', label: '밝게' },
  { value: 'dark', label: '어둡게' },
] as const

const never = () => () => {}

export function MePage({
  name,
  csrf,
}: {
  readonly name: string
  readonly csrf: string
}) {
  const { theme, setTheme } = useTheme()
  // 고른 테마는 브라우저만 안다. 서버가 그린 것과 달라지지 않게 화면이 뜬 뒤에 보인다.
  const mounted = useSyncExternalStore(
    never,
    () => true,
    () => false
  )
  return (
    <div className="mx-auto flex max-w-[560px] flex-col gap-4">
      <PageTitle text="내 정보" />
      <h1 className="text-2xl leading-8 font-semibold">내 정보</h1>
      <div className="bg-card flex items-center gap-3 rounded-lg border p-4">
        <Avatar name={name} />
        <span className="min-w-0 truncate text-sm font-medium">{name}</span>
      </div>
      <div className="bg-card flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4">
        <span className="text-sm font-medium">화면 색</span>
        <Segmented
          label="화면 색"
          value={mounted ? ((theme ?? 'system') as 'system') : ''}
          onChange={setTheme}
          options={THEMES}
        />
      </div>
      <form action="/api/auth/oidc/logout" method="post">
        <input type="hidden" name="csrf" value={csrf} />
        <Button
          type="submit"
          variant="secondary"
          size="mobile"
          className="w-full"
        >
          <LogOut /> 로그아웃
        </Button>
      </form>
    </div>
  )
}
