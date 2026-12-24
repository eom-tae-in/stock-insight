import type { Metadata } from 'next'
import { MePage } from '@/components/layout/me-page'
import { requestSession } from '@/server/oidc/http'

export const metadata: Metadata = { title: '내 정보' }

export default async function Page() {
  const session = await requestSession()
  return <MePage name={session.displayName} csrf={session.csrf} />
}
