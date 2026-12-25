import { cookies } from 'next/headers'
import { NextResponse } from 'next/server'
import { OidcError, authCookieName } from './config'
import { readSession } from './session'
import { logError } from '../tracing'

export async function requestSession() {
  const session = await readSession(
    (await cookies()).get(authCookieName())?.value
  )
  if (!session) throw new OidcError('UNAUTHORIZED', 401)
  return session
}

/** 누구나 보는 화면에서 쓴다. 세션을 읽지 못해도 화면은 보여 준다. */
export async function isSignedIn(): Promise<boolean> {
  try {
    await requestSession()
    return true
  } catch (error: unknown) {
    if (!(error instanceof OidcError && error.status === 401))
      logError('세션을 읽지 못했다', error)
    return false
  }
}

export function oidcErrorResponse(error: unknown): NextResponse {
  if (error instanceof OidcError)
    return NextResponse.json(
      { error: error.code },
      {
        status: error.status,
        headers: { 'Cache-Control': 'no-store' },
      }
    )
  return NextResponse.json(
    { error: 'SERVICE_UNAVAILABLE' },
    {
      status: 503,
      headers: { 'Cache-Control': 'no-store' },
    }
  )
}
