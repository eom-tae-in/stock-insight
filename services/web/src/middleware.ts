import { NextRequest, NextResponse } from 'next/server'
import { contentSecurityPolicy } from '@/server/csp'
import { authCookieName, oidcConfig, safeOidcNext } from '@/server/oidc/config'
import { readSession } from '@/server/oidc/session'
import { injectTrace, logError } from '@/server/tracing'

const PUBLIC_API_PATHS: ReadonlySet<string> = new Set([
  '/api/auth/oidc/login',
  '/api/auth/oidc/callback',
  '/api/mail/confirm',
  '/api/mail/unsubscribe',
])

/** 로그인하지 않아도 보는 화면. 사용자의 데이터를 부르지 않는다. */
const PUBLIC_PAGES: ReadonlySet<string> = new Set([
  '/intro',
  '/example',
  '/terms',
  '/privacy',
  '/mail/confirm',
  '/mail/unsubscribe',
])

export async function middleware(request: NextRequest) {
  const nonce = crypto.randomUUID()
  const policy = contentSecurityPolicy(nonce)
  // Next.js는 요청에 적힌 정책에서 nonce를 읽어 자기 스크립트에 붙인다.
  const headers = new Headers(request.headers)
  headers.set('content-security-policy', policy)
  headers.set('x-nonce', nonce)
  // 여기서 만든 추적 번호를 넘겨야 뒤에서 처리하는 일이 같은 추적으로 이어진다.
  injectTrace(headers)
  const response = await route(request, { request: { headers } })
  response.headers.set('content-security-policy', policy)
  return response
}

/** 로그인하지 않았으면 API에는 401 JSON을 주고, 화면은 로그인으로 보낸다. */
async function route(
  request: NextRequest,
  pass: { request: { headers: Headers } }
): Promise<NextResponse> {
  const { pathname, search } = request.nextUrl
  if (PUBLIC_API_PATHS.has(pathname) || PUBLIC_PAGES.has(pathname))
    return NextResponse.next(pass)
  const isApi = pathname.startsWith('/api/')
  const isLogin = pathname === '/login'

  let signedIn: boolean
  try {
    const session = await readSession(
      request.cookies.get(authCookieName())?.value
    )
    signedIn = session !== null
  } catch (error: unknown) {
    if (isLogin) return NextResponse.next(pass)
    logError('세션을 읽지 못했다', error)
    return isApi
      ? NextResponse.json({ error: 'AUTH_UNAVAILABLE' }, { status: 503 })
      : new NextResponse(null, { status: 503 })
  }

  const { origin } = oidcConfig()
  if (isLogin) {
    if (!signedIn) return NextResponse.next(pass)
    const next = safeOidcNext(request.nextUrl.searchParams.get('next'))
    return NextResponse.redirect(new URL(next, origin))
  }
  if (signedIn) return NextResponse.next(pass)
  if (isApi)
    return NextResponse.json({ error: 'UNAUTHORIZED' }, { status: 401 })
  // 첫 화면은 주소를 바꾸지 않고 소개를 보여 준다.
  if (pathname === '/')
    return NextResponse.rewrite(new URL('/intro', request.url), pass)
  const login = new URL('/login', origin)
  login.searchParams.set('next', `${pathname}${search}`)
  return NextResponse.redirect(login)
}

export const config = {
  runtime: 'nodejs',
  matcher: [
    '/((?!_next/static|_next/image|favicon.ico|manifest.webmanifest|sw.js|offline.html|.*\\.(?:svg|png|jpg|jpeg|gif|webp)$).*)',
  ],
}
