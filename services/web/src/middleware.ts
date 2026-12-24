import { NextRequest, NextResponse } from 'next/server'
import { authCookieName, oidcConfig, safeOidcNext } from '@/server/oidc/config'
import { readSession } from '@/server/oidc/session'

const PUBLIC_API_PATHS: ReadonlySet<string> = new Set([
  '/api/auth/oidc/login',
  '/api/auth/oidc/callback',
])

/** 로그인하지 않았으면 API에는 401 JSON을 주고, 화면은 로그인으로 보낸다. */
export async function middleware(request: NextRequest) {
  const { pathname, search } = request.nextUrl
  if (PUBLIC_API_PATHS.has(pathname)) return NextResponse.next()
  const isApi = pathname.startsWith('/api/')
  const isLogin = pathname === '/login'

  let signedIn: boolean
  try {
    const session = await readSession(
      request.cookies.get(authCookieName())?.value
    )
    signedIn = session !== null
  } catch (error: unknown) {
    if (isLogin) return NextResponse.next()
    console.error('세션을 읽지 못했다', error)
    return isApi
      ? NextResponse.json({ error: 'AUTH_UNAVAILABLE' }, { status: 503 })
      : new NextResponse(null, { status: 503 })
  }

  const { origin } = oidcConfig()
  if (isLogin) {
    if (!signedIn) return NextResponse.next()
    const next = safeOidcNext(request.nextUrl.searchParams.get('next'))
    return NextResponse.redirect(new URL(next, origin))
  }
  if (signedIn) return NextResponse.next()
  if (isApi)
    return NextResponse.json({ error: 'UNAUTHORIZED' }, { status: 401 })
  const login = new URL('/login', origin)
  if (pathname !== '/') login.searchParams.set('next', `${pathname}${search}`)
  return NextResponse.redirect(login)
}

export const config = {
  runtime: 'nodejs',
  matcher: [
    '/((?!_next/static|_next/image|favicon.ico|.*\\.(?:svg|png|jpg|jpeg|gif|webp)$).*)',
  ],
}
