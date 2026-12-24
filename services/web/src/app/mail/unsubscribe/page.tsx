import type { Metadata } from 'next'
import { MailLink } from '@/components/mail/mail-link'

export const metadata: Metadata = {
  title: '메일 그만 받기',
  // 주소에 메일을 받은 사람만 아는 값이 있다.
  referrer: 'no-referrer',
  robots: { index: false },
}

export default async function Page({
  searchParams,
}: {
  readonly searchParams: Promise<{ token?: string }>
}) {
  const { token } = await searchParams
  return <MailLink action="unsubscribe" token={String(token ?? '')} />
}
