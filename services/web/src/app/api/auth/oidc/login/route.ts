import { NextRequest, NextResponse } from 'next/server'
import * as oidc from 'openid-client'
import {
  authCookieOptions,
  isOidcMode,
  loginCookieName,
  oidcConfig,
  safeOidcNext,
  socialProviderSchema,
} from '@/server/oidc/config'
import { authStore, seal } from '@/server/oidc/store'
import { authorizationUrl } from '@/server/oidc/provider'
import { randomSecret } from '@/server/oidc/session'

export async function GET(request: NextRequest) {
  if (!isOidcMode())
    return NextResponse.json({ error: 'OIDC_DISABLED' }, { status: 404 })
  const provider = socialProviderSchema.safeParse(
    request.nextUrl.searchParams.get('provider')
  )
  if (!provider.success)
    return NextResponse.json({ error: 'PROVIDER_INVALID' }, { status: 400 })
  try {
    const id = randomSecret()
    const flow = {
      state: oidc.randomState(),
      nonce: oidc.randomNonce(),
      verifier: oidc.randomPKCECodeVerifier(),
      next: safeOidcNext(request.nextUrl.searchParams.get('next')),
    }
    const url = await authorizationUrl(flow, provider.data)
    await (await authStore()).put(`flow:${id}`, seal(flow), 600)
    const response = NextResponse.redirect(url)
    response.cookies.set(loginCookieName(), id, {
      ...authCookieOptions(),
      maxAge: 600,
    })
    response.headers.set('Cache-Control', 'no-store')
    return response
  } catch (error: unknown) {
    console.error('로그인을 시작하지 못했다', error)
    const response = NextResponse.redirect(
      new URL('/login?error=auth_error', oidcConfig().origin)
    )
    response.headers.set('Cache-Control', 'no-store')
    return response
  }
}
