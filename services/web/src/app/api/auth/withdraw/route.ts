import { NextRequest, NextResponse } from 'next/server'
import { withdrawAccount } from '@/server/account'
import { authCookieName, authCookieOptions } from '@/server/oidc/config'
import { oidcErrorResponse, requestSession } from '@/server/oidc/http'
import { checkCsrf, deleteUserSessions } from '@/server/oidc/session'

/** 탈퇴. 계정을 지운 뒤 이 사람의 세션을 다른 기기의 것까지 모두 지운다. */
export async function POST(request: NextRequest) {
  try {
    const session = await requestSession()
    checkCsrf(
      request.headers.get('origin'),
      request.headers.get('x-csrf-token'),
      session
    )
    await withdrawAccount(session.accessToken)
    await deleteUserSessions(session.subject)
    const response = new NextResponse(null, { status: 204 })
    response.cookies.set(authCookieName(), '', {
      ...authCookieOptions(),
      maxAge: 0,
    })
    response.headers.set('Cache-Control', 'no-store')
    return response
  } catch (error: unknown) {
    return oidcErrorResponse(error)
  }
}
