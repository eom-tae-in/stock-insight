import type { Metadata } from 'next'
import { NoticesPage } from '@/components/notices/notices-page'

export const metadata: Metadata = { title: '공지' }

export default function Page() {
  return <NoticesPage />
}
