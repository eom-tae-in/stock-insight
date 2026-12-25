'use client'
import Link from 'next/link'
import { usePathname } from 'next/navigation'
import type { ReactNode } from 'react'
import {
  ChartLine,
  Ellipsis,
  Hash,
  LayoutDashboard,
  LogOut,
  Megaphone,
  Moon,
  Search,
  Settings,
  ShieldCheck,
  Sun,
  UserRound,
  type LucideIcon,
} from 'lucide-react'
import { useTheme } from 'next-themes'
import { useAccount, useCards } from '@/lib/api/queries'
import { cn } from '@/lib/utils'
import { SearchDialog } from '@/components/search/search-dialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { NoticeBanner } from '@/components/notices/notice-banner'
import { Brand } from './brand'
import { MobileTitle, TitleProvider, TopbarTitle } from './page-title'

export const LOGOUT_FORM = 'logout-form'

export function AppShell({
  name,
  csrf,
  children,
}: {
  readonly name: string
  readonly csrf: string
  readonly children: ReactNode
}) {
  return (
    <TitleProvider>
      <a
        href="#main"
        className="bg-primary text-primary-foreground sr-only z-50 rounded-md px-4 py-2 focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
      >
        본문으로 바로 가기
      </a>
      <div className="flex min-h-dvh">
        <Sidebar name={name} />
        <div className="flex min-w-0 flex-1 flex-col">
          <header className="bg-background/95 border-border-subtle sticky top-0 z-30 flex h-16 items-center justify-between gap-4 border-b px-8 max-md:h-[52px] max-md:px-4">
            <div className="min-w-0 max-md:hidden">
              <TopbarTitle />
            </div>
            <div className="min-w-0 md:hidden">
              <MobileTitle fallback={<Brand />} />
            </div>
            <div className="flex items-center gap-3">
              <SearchDialog />
              <ThemeToggle />
            </div>
          </header>
          <NoticeBanner />
          <main
            id="main"
            tabIndex={-1}
            className="mx-auto w-full max-w-[1360px] flex-1 px-8 py-7 outline-none max-md:px-4 max-md:pt-5 max-md:pb-28"
          >
            {children}
          </main>
        </div>
      </div>
      <TabBar />
      <form id={LOGOUT_FORM} action="/api/auth/oidc/logout" method="post">
        <input type="hidden" name="csrf" value={csrf} />
      </form>
    </TitleProvider>
  )
}

const isCurrent = (path: string, href: string) =>
  path === href || (href !== '/' && path.startsWith(`${href}/`))

function Sidebar({ name }: { readonly name: string }) {
  const keywords = useCards('KEYWORDS')
  const stocks = useCards('STOCKS')
  const account = useAccount()
  return (
    <aside className="bg-sidebar border-border-subtle sticky top-0 flex h-dvh w-60 shrink-0 flex-col border-r px-4 py-[22px] max-md:hidden">
      <div className="px-2">
        <Brand />
      </div>
      <nav aria-label="주 메뉴" className="mt-7 flex flex-col gap-0.5">
        <NavItem href="/" icon={LayoutDashboard} label="홈" />
        <NavItem
          href="/keywords"
          icon={Hash}
          count={keywords.data?.length}
          label="내 키워드"
        />
        <NavItem
          href="/stocks"
          icon={ChartLine}
          count={stocks.data?.length}
          label="내 종목"
        />
      </nav>
      <nav aria-label="보조 메뉴" className="mt-auto flex flex-col gap-0.5">
        {account.data?.admin && (
          <NavItem href="/admin" icon={ShieldCheck} label="관리자" />
        )}
        <NavItem href="/notices" icon={Megaphone} label="공지" />
        <NavItem href="/settings" icon={Settings} label="설정" />
      </nav>
      <div className="mt-4 flex items-center gap-2.5 px-2">
        <Avatar name={name} />
        <span className="min-w-0 flex-1 truncate text-[13px] font-medium">
          {name}
        </span>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon-sm" aria-label="계정 메뉴">
              <Ellipsis />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" side="top" className="w-40">
            <DropdownMenuItem asChild>
              <button type="submit" form={LOGOUT_FORM} className="w-full">
                <LogOut /> 로그아웃
              </button>
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </aside>
  )
}

export function Avatar({ name }: { readonly name: string }) {
  return (
    <span
      aria-hidden
      className="bg-brand-subtle text-brand-text flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-semibold"
    >
      {[...name][0]?.toUpperCase()}
    </span>
  )
}

// 화면이 모두 로그인한 사람마다 달라서, 링크가 보일 때 미리 받는 것(prefetch)에는 쓸 내용이 없다.
// 서버의 CPU만 쓰므로 자주 보이는 링크에서는 끈다(ADR-0039).
function NavItem({
  href,
  icon: Icon,
  label,
  count,
}: {
  readonly href: string
  readonly icon: LucideIcon
  readonly label: string
  readonly count?: number
}) {
  const current = isCurrent(usePathname(), href)
  return (
    <Link
      href={href}
      prefetch={false}
      aria-current={current ? 'page' : undefined}
      className={cn(
        'flex h-[38px] items-center gap-3 rounded-md px-3 text-sm font-medium transition-colors',
        current
          ? 'bg-brand-subtle text-brand-text'
          : 'text-text-secondary hover:bg-surface-raised'
      )}
    >
      <Icon aria-hidden className="size-[18px]" />
      <span className="flex-1">{label}</span>
      {count !== undefined && (
        <span className="text-xs tabular-nums" aria-label={`${count}개`}>
          {count}
        </span>
      )}
    </Link>
  )
}

const TABS = [
  { href: '/', icon: LayoutDashboard, label: '홈' },
  { href: '/keywords', icon: Hash, label: '내 키워드' },
  { href: '/stocks', icon: ChartLine, label: '내 종목' },
  { href: '/search', icon: Search, label: '검색' },
  { href: '/me', icon: UserRound, label: '내 정보' },
] as const

function TabBar() {
  const path = usePathname()
  return (
    <nav
      aria-label="주 메뉴"
      className="bg-card border-border-subtle fixed inset-x-0 bottom-0 z-30 flex border-t pb-[env(safe-area-inset-bottom)] md:hidden"
    >
      {TABS.map(({ href, icon: Icon, label }) => {
        const current = isCurrent(path, href)
        return (
          <Link
            key={href}
            href={href}
            prefetch={false}
            aria-current={current ? 'page' : undefined}
            className={cn(
              'flex h-14 flex-1 flex-col items-center justify-center gap-1 text-[11px] font-medium',
              current ? 'text-brand-text' : 'text-text-tertiary'
            )}
          >
            <Icon aria-hidden className="size-5" />
            {label}
          </Link>
        )
      })}
    </nav>
  )
}

function ThemeToggle() {
  const { resolvedTheme, setTheme } = useTheme()
  return (
    <Button
      variant="ghost"
      size="icon"
      aria-label="밝은 화면과 어두운 화면 바꾸기"
      onClick={() => setTheme(resolvedTheme === 'dark' ? 'light' : 'dark')}
    >
      <Sun className="dark:hidden" />
      <Moon className="hidden dark:block" />
    </Button>
  )
}
