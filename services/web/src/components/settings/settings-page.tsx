'use client'
import { useState, useSyncExternalStore } from 'react'
import { useTheme } from 'next-themes'
import { LOGOUT_FORM } from '@/components/layout/app-shell'
import { PageTitle } from '@/components/layout/page-title'
import { LegalLinks } from '@/components/legal/legal-links'
import { Button } from '@/components/ui/button'
import { Segmented } from '@/components/ui/segmented'
import { useAccount } from '@/lib/api/queries'
import { PROVIDER_NAMES } from '@/lib/account'
import { InstallSetting } from './install-setting'
import { Setting } from './setting'
import { WeeklyMailSetting } from './weekly-mail-setting'
import { WithdrawDialog } from './withdraw-dialog'

const THEMES = [
  { value: 'system', label: '시스템' },
  { value: 'light', label: '라이트' },
  { value: 'dark', label: '다크' },
] as const

const never = () => () => {}

export function SettingsPage() {
  const [withdrawing, setWithdrawing] = useState(false)
  return (
    <div className="mx-auto flex max-w-[720px] flex-col gap-4">
      <PageTitle text="설정" />
      <h1 className="text-2xl leading-8 font-semibold">설정</h1>
      <WeeklyMailSetting />
      <ThemeSetting />
      <InstallSetting />
      <AccountSetting />
      <Setting title="탈퇴" description="카드와 설정을 모두 지워요">
        <Button variant="danger" onClick={() => setWithdrawing(true)}>
          탈퇴하기
        </Button>
      </Setting>
      <LegalLinks className="mt-4" />
      {withdrawing && <WithdrawDialog onClose={() => setWithdrawing(false)} />}
    </div>
  )
}

function ThemeSetting() {
  const { theme, setTheme } = useTheme()
  // 고른 테마는 브라우저만 안다. 서버가 그린 것과 달라지지 않게 화면이 뜬 뒤에 보인다.
  const mounted = useSyncExternalStore(
    never,
    () => true,
    () => false
  )
  return (
    <Setting title="화면 모드">
      <Segmented
        label="화면 모드"
        value={mounted ? ((theme ?? 'system') as 'system') : ''}
        onChange={setTheme}
        options={THEMES}
      />
    </Setting>
  )
}

function AccountSetting() {
  const { data } = useAccount()
  return (
    <Setting
      title="로그인한 계정"
      description={
        data &&
        [PROVIDER_NAMES[data.provider], data.email].filter(Boolean).join(' · ')
      }
    >
      <Button type="submit" form={LOGOUT_FORM} variant="secondary">
        로그아웃
      </Button>
    </Setting>
  )
}
