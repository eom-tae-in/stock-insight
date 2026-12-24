import type { NextRequest } from 'next/server'
import { oidcConfig } from './oidc/config'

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
    const response = await fetch(
      new URL(`/api/v1/weekly-mail/${action}`, oidcConfig().gateway),
      {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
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
    console.error('메일의 링크를 처리하지 못했다', error)
    return Response.json({ error: 'SERVICE_UNAVAILABLE' }, { status: 503 })
  }
}
