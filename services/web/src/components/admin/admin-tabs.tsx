'use client'
import Link from 'next/link'
import { usePathname } from 'next/navigation'
import { Lock } from 'lucide-react'
import { Message } from '@/components/common/message'
import { PageTitle } from '@/components/layout/page-title'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

const TABS = [
  { href: '/admin', label: '수집 상태' },
  { href: '/admin/failures', label: '실패 목록' },
  { href: '/admin/users', label: '사용자' },
  { href: '/admin/notices', label: '공지' },
  { href: '/admin/splits', label: '분할 기록' },
] as const

export function AdminTabs() {
  const path = usePathname()
  return (
    <>
      <PageTitle text="관리자" />
      <h1 className="text-2xl leading-8 font-semibold">관리자</h1>
      <nav
        aria-label="관리자"
        className="border-border-subtle -mx-1 flex overflow-x-auto border-b px-1"
      >
        {TABS.map(({ href, label }) => (
          <Link
            key={href}
            href={href}
            aria-current={path === href ? 'page' : undefined}
            className={cn(
              'flex h-10 items-center border-b-2 px-3 text-sm whitespace-nowrap max-md:h-11',
              path === href
                ? 'border-primary text-foreground font-semibold'
                : 'text-text-secondary hover:text-foreground border-transparent'
            )}
          >
            {label}
          </Link>
        ))}
      </nav>
    </>
  )
}

export function NotAllowed() {
  return (
    <>
      <PageTitle text="관리자" />
      <Message
        as="h1"
        icon={Lock}
        title="볼 수 없는 화면이에요"
        description="관리자만 들어올 수 있어요"
        action={
          <Button asChild variant="secondary">
            <Link href="/">홈으로</Link>
          </Button>
        }
      />
    </>
  )
}
