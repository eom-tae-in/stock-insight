import type { Metadata } from 'next'
import { NoticePage } from '@/components/notices/notices-page'

export const metadata: Metadata = { title: '공지' }

export default async function Page({
  params,
}: {
  readonly params: Promise<{ id: string }>
}) {
  return <NoticePage id={(await params).id} />
}
