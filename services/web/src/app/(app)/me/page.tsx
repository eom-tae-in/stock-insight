import type { Metadata } from 'next'
import { MePage } from '@/components/layout/me-page'
import { requestSession } from '@/server/oidc/http'

export const metadata: Metadata = { title: '내 정보' }

export default async function Page() {
  return <MePage name={(await requestSession()).displayName} />
}
