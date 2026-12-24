import type { NextRequest } from 'next/server'
import { OidcError, oidcConfig } from './oidc/config'
import { checkCsrf, deleteUserSessions, type WebSession } from './oidc/session'

const TIMEOUT_MS = 15_000
const MAX_BODY_BYTES = 64 * 1024
const PASSED_HEADERS = ['content-type', 'retry-after', 'location'] as const
/** 브라우저가 부를 수 있는 API. 서비스끼리만 쓰는 internal은 여기서도 막는다. */
const PUBLIC_RESOURCES: ReadonlySet<string> = new Set([
  'account',
  'admin',
  'cards',
  'usage',
  'collection-requests',
  'discovery-requests',
  'series-views',
  'notices',
  'popular',
  'evidence-default',
  'weekly-mail',
  'stocks',
  'price-series',
  'interest-keys',
  'interest-series',
  'relations',
  'discoveries',
])

/** 브라우저의 요청에 로그인 토큰을 붙여 api-gateway로 보낸다. 토큰은 브라우저에 주지 않는다. */
export async function forwardToGateway(
  request: NextRequest,
  path: readonly string[],
  session: WebSession
): Promise<Response> {
  const [resource] = path
  if (
    !resource ||
    !PUBLIC_RESOURCES.has(resource) ||
    // 탈퇴는 세션도 함께 지우는 /api/auth/withdraw에서만 한다.
    (resource === 'account' && request.method !== 'GET') ||
    path.some(part => part === '' || part === '.' || part === '..')
  )
    throw new OidcError('NOT_FOUND', 404)
  const hasBody = request.method !== 'GET'
  if (hasBody)
    checkCsrf(
      request.headers.get('origin'),
      request.headers.get('x-csrf-token'),
      session
    )

  const target = new URL(
    `/api/v1/${path.map(encodeURIComponent).join('/')}`,
    oidcConfig().gateway
  )
  target.search = request.nextUrl.search
  const headers = new Headers({
    Authorization: `Bearer ${session.accessToken}`,
    Accept: 'application/json, application/problem+json',
  })
  const contentType = request.headers.get('content-type')
  if (contentType) headers.set('content-type', contentType)

  const body = hasBody ? await request.arrayBuffer() : undefined
  if (body && body.byteLength > MAX_BODY_BYTES)
    throw new OidcError('BODY_TOO_LARGE', 413)

  const response = await fetch(target, {
    method: request.method,
    headers,
    body: body?.byteLength ? body : undefined,
    cache: 'no-store',
    redirect: 'manual',
    signal: AbortSignal.timeout(TIMEOUT_MS),
  })
  // 정지한 사람은 남은 토큰의 수명을 기다리지 않고 바로 로그아웃시킨다.
  const suspended = suspendedUser(request.method, path)
  if (response.ok && suspended) await deleteUserSessions(suspended)

  const passed = new Headers({ 'Cache-Control': 'no-store' })
  for (const name of PASSED_HEADERS) {
    const value = response.headers.get(name)
    if (value) passed.set(name, value)
  }
  return new Response(response.body, {
    status: response.status,
    headers: passed,
  })
}

function suspendedUser(
  method: string,
  [area, kind, userId, action, ...rest]: readonly string[]
): string | undefined {
  return method === 'PUT' &&
    area === 'admin' &&
    kind === 'accounts' &&
    action === 'suspension' &&
    rest.length === 0
    ? userId
    : undefined
}
