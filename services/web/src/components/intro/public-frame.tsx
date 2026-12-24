import type { ReactNode } from 'react'
import Link from 'next/link'
import { Brand } from '@/components/layout/brand'
import { LegalLinks } from '@/components/legal/legal-links'
import { Button } from '@/components/ui/button'

/** 로그인하지 않아도 보는 화면의 틀 */
export function PublicFrame({
  signedIn,
  children,
}: {
  readonly signedIn: boolean
  readonly children: ReactNode
}) {
  return (
    <>
      <header className="flex h-[72px] items-center justify-between px-8 max-md:h-[52px] max-md:px-4">
        <Brand />
        <Button asChild className="max-md:h-10">
          {signedIn ? (
            <Link href="/">홈으로</Link>
          ) : (
            <Link href="/login">로그인</Link>
          )}
        </Button>
      </header>
      <main className="mx-auto w-full max-w-[1200px] px-8 pt-10 pb-16 max-md:px-4 max-md:pt-6 max-md:pb-10">
        {children}
      </main>
      <footer className="border-border-subtle border-t px-4 py-6">
        <LegalLinks />
      </footer>
    </>
  )
}
