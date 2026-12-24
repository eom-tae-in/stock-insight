import type { ReactNode } from 'react'
import { redirect } from 'next/navigation'
import { AppShell } from '@/components/layout/app-shell'
import { QueryProvider } from '@/components/providers/query-provider'
import { requestSession } from '@/server/oidc/http'
import { OidcError } from '@/server/oidc/config'

async function currentSession() {
  try {
    return await requestSession()
  } catch (error: unknown) {
    if (error instanceof OidcError && error.status === 401) return null
    throw error
  }
}

export default async function AppLayout({
  children,
}: {
  readonly children: ReactNode
}) {
  const session = await currentSession()
  if (!session) redirect('/login')
  return (
    <>
      <meta name="csrf-token" content={session.csrf} />
      <QueryProvider>
        <AppShell name={session.displayName} csrf={session.csrf}>
          {children}
        </AppShell>
      </QueryProvider>
    </>
  )
}
