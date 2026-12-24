'use client'
import Link from 'next/link'
import { ChevronRight, LogOut } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { PROVIDER_NAMES } from '@/lib/account'
import { useAccount } from '@/lib/api/queries'
import { Avatar, LOGOUT_FORM } from './app-shell'
import { PageTitle } from './page-title'

const LINKS = [
  { href: '/notices', label: '공지' },
  { href: '/settings', label: '설정' },
  { href: '/terms', label: '이용약관' },
  { href: '/privacy', label: '개인정보처리방침' },
] as const

export function MePage({ name }: { readonly name: string }) {
  const { data } = useAccount()
  const links = data?.admin
    ? [{ href: '/admin', label: '관리자' }, ...LINKS]
    : LINKS
  return (
    <div className="mx-auto flex max-w-[560px] flex-col gap-4">
      <PageTitle text="내 정보" />
      <h1 className="text-2xl leading-8 font-semibold">내 정보</h1>
      <div className="bg-card flex items-center gap-3 rounded-lg border p-4">
        <Avatar name={name} />
        <div className="min-w-0">
          <p className="truncate text-sm font-medium">{name}</p>
          {data?.email && (
            <p className="text-text-tertiary text-xs leading-4">
              {PROVIDER_NAMES[data.provider]}로 로그인
            </p>
          )}
        </div>
      </div>
      <nav
        aria-label="내 정보"
        className="bg-card divide-border-subtle divide-y rounded-lg border"
      >
        {links.map(({ href, label }) => (
          <Link
            key={href}
            href={href}
            className="flex h-12 items-center justify-between px-4 text-sm font-medium"
          >
            {label}
            <ChevronRight aria-hidden className="text-text-tertiary size-4" />
          </Link>
        ))}
      </nav>
      <Button
        type="submit"
        form={LOGOUT_FORM}
        variant="secondary"
        size="mobile"
      >
        <LogOut /> 로그아웃
      </Button>
    </div>
  )
}
