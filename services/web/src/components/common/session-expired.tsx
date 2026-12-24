'use client'
import Link from 'next/link'
import { usePathname, useSearchParams } from 'next/navigation'
import { LogIn } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Message } from './message'

export function SessionExpired() {
  const path = usePathname()
  const search = useSearchParams().toString()
  const next = encodeURIComponent(search ? `${path}?${search}` : path)
  return (
    <main className="bg-background flex min-h-dvh items-center justify-center">
      <Message
        as="h1"
        icon={LogIn}
        title="다시 로그인해 주세요"
        description="오래 쓰지 않아 로그아웃됐어요. 로그인하면 보던 화면으로 돌아가요."
        action={
          <Button asChild>
            <Link href={`/login?next=${next}`}>로그인하기</Link>
          </Button>
        }
      />
    </main>
  )
}
