import type { Metadata } from 'next'
import type { ReactNode } from 'react'
import { AdminTabs, NotAllowed } from '@/components/admin/admin-tabs'
import { isAdmin } from '@/server/account'
import { requestSession } from '@/server/oidc/http'

export const metadata: Metadata = { title: '관리자' }

/** 화면만 가린다. 데이터는 서비스가 토큰으로 다시 확인한다. */
export default async function AdminLayout({
  children,
}: {
  readonly children: ReactNode
}) {
  const { accessToken } = await requestSession()
  if (!(await isAdmin(accessToken))) return <NotAllowed />
  return (
    <div className="flex flex-col gap-5">
      <AdminTabs />
      {children}
    </div>
  )
}
