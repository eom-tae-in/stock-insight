import type { NextRequest } from 'next/server'
import { oidcConfig } from './oidc/config'
import { logError, tracedFetch } from './tracing'

/**
 * 브라우저의 IP. api-gateway가 로그인하지 않은 요청을 IP마다 센다.
 * 운영에서는 Cloudflare가 적은 값을 쓴다. 그 길로만 들어오므로 지어낼 수 없다.
 * 없으면 바로 앞의 프록시가 X-Forwarded-For의 맨 뒤에 적은 값이다. 그 앞은 브라우저가 지어낼 수 있다.
 */
export function clientIp(headers: Headers): string {
  return (
    headers.get('cf-connecting-ip') ??
    headers.get('x-forwarded-for')?.split(',').at(-1)?.trim() ??
    ''
  )
}

/**
 * 메일의 링크에서 온 요청을 넘긴다. 로그인하지 않은 기기와 메일 업체의 서버도 부르므로
 * 세션과 CSRF 대신, 메일을 받은 사람만 아는 token을 analysis가 확인한다.
 */
export async function forwardMailLink(
  request: NextRequest,
  action: 'confirmation' | 'unsubscription'
): Promise<Response> {
  const token = request.nextUrl.searchParams.get('token') ?? ''
  try {
    const response = await tracedFetch(
      new URL(`/api/v1/weekly-mail/${action}`, oidcConfig().gateway),
      {
        method: 'POST',
        headers: {
          'content-type': 'application/json',
          'x-client-ip': clientIp(request.headers),
        },
        body: JSON.stringify({ token: token.slice(0, 100) }),
        cache: 'no-store',
        redirect: 'manual',
        signal: AbortSignal.timeout(10_000),
      }
    )
    return new Response(response.body, {
      status: response.status,
      headers: {
        'content-type':
          response.headers.get('content-type') ?? 'application/json',
        'Cache-Control': 'no-store',
      },
    })
  } catch (error: unknown) {
    logError('메일의 링크를 처리하지 못했다', error)
    return Response.json({ error: 'SERVICE_UNAVAILABLE' }, { status: 503 })
  }
}
