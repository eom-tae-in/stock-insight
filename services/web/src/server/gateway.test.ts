// @vitest-environment node
import { createServer, type IncomingMessage, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import {
  afterAll,
  beforeAll,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from 'vitest'
import { NextRequest } from 'next/server'
import { forwardToGateway } from './gateway'
import { deleteUserSessions, type WebSession } from './oidc/session'

vi.mock('./oidc/session', async load => ({
  ...(await load<typeof import('./oidc/session')>()),
  deleteUserSessions: vi.fn(async () => undefined),
}))

const session: WebSession = {
  accessToken: 'access',
  refreshToken: 'refresh',
  idToken: 'id',
  accessExpiresAt: Date.now() + 60_000,
  displayName: '카카오 계정',
  csrf: 'c'.repeat(43),
  expiresAt: Date.now() + 60_000,
} as WebSession

describe('forwardToGateway', () => {
  let server: Server
  let seen: { request: IncomingMessage; body: string }[] = []
  let answer = { status: 200, type: 'application/json', body: '{"ok":true}' }

  beforeAll(async () => {
    server = createServer((request, response) => {
      let body = ''
      request.on('data', chunk => (body += chunk))
      request.on('end', () => {
        seen.push({ request, body })
        response.writeHead(answer.status, {
          'content-type': answer.type,
          'retry-after': '30',
          'set-cookie': 'inner=1',
        })
        response.end(answer.status === 204 ? undefined : answer.body)
      })
    })
    await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve))
    const { port } = server.address() as AddressInfo
    vi.stubEnv('OIDC_ISSUER', 'http://localhost:8081')
    vi.stubEnv('OIDC_CLIENT_ID', 'web')
    vi.stubEnv('OIDC_CLIENT_SECRET', 'secret')
    vi.stubEnv('OIDC_ALLOW_LOCAL_HTTP', 'true')
    vi.stubEnv('WEB_ORIGIN', 'http://localhost:3000')
    vi.stubEnv('ANALYSIS_GATEWAY_URL', `http://127.0.0.1:${port}`)
    vi.stubEnv('WEB_SESSION_REDIS_URL', 'redis://localhost:6379')
    vi.stubEnv('WEB_SESSION_ENCRYPTION_KEY', '0'.repeat(64))
  })
  afterAll(() => {
    vi.unstubAllEnvs()
    server.close()
  })
  beforeEach(() => {
    seen = []
    answer = { status: 200, type: 'application/json', body: '{"ok":true}' }
  })

  const call = (
    path: string,
    init?: ConstructorParameters<typeof NextRequest>[1]
  ) => {
    const request = new NextRequest(
      `http://localhost:3000/api/v1/${path}`,
      init
    )
    return forwardToGateway(
      request,
      request.nextUrl.pathname.split('/').slice(3).map(decodeURIComponent),
      session
    )
  }

  it('토큰을 붙여 보내고 상태, 본문, 다시 시도할 시간만 돌려준다', async () => {
    answer = {
      status: 429,
      type: 'application/problem+json',
      body: '{"code":"RATE_LIMITED"}',
    }
    const response = await call(
      `price-series?keys=${encodeURIComponent('KR|1')}&keys=b&interval=week`
    )
    expect(response.status).toBe(429)
    expect(await response.json()).toEqual({ code: 'RATE_LIMITED' })
    expect(response.headers.get('content-type')).toBe(
      'application/problem+json'
    )
    expect(response.headers.get('retry-after')).toBe('30')
    expect(response.headers.get('cache-control')).toBe('no-store')
    expect(response.headers.get('set-cookie')).toBeNull()
    expect(seen[0].request.url).toBe(
      '/api/v1/price-series?keys=KR%7C1&keys=b&interval=week'
    )
    expect(seen[0].request.headers.authorization).toBe('Bearer access')
    expect(seen[0].request.headers.cookie).toBeUndefined()
  })

  it('바꾸는 요청은 우리 화면에서 온 것만 보낸다', async () => {
    const body = JSON.stringify({ collection: 'STOCKS' })
    const send = (headers: Record<string, string>) =>
      call('cards', { method: 'POST', body, headers })
    const good = {
      origin: 'http://localhost:3000',
      'x-csrf-token': session.csrf,
      'content-type': 'application/json',
    }
    await expect(send({ ...good, 'x-csrf-token': 'x' })).rejects.toMatchObject({
      status: 403,
    })
    await expect(
      send({ ...good, origin: 'https://evil.example' })
    ).rejects.toMatchObject({ status: 403 })
    expect(seen).toHaveLength(0)
    expect((await send(good)).status).toBe(200)
    expect(seen[0].body).toBe(body)
  })

  it('정지에 성공했을 때만 그 사람의 세션을 지운다', async () => {
    const send = (method: string, path: string) =>
      call(path, {
        method,
        headers: {
          origin: 'http://localhost:3000',
          'x-csrf-token': session.csrf,
        },
      })
    answer = { status: 409, type: 'application/problem+json', body: '{}' }
    await send('PUT', 'admin/accounts/someone/suspension')
    answer = { status: 204, type: 'application/json', body: '' }
    await send('DELETE', 'admin/accounts/someone/suspension')
    await send('PUT', 'notices/someone/dismissal')
    expect(deleteUserSessions).not.toHaveBeenCalled()
    await send('PUT', 'admin/accounts/someone/suspension')
    expect(deleteUserSessions).toHaveBeenCalledExactlyOnceWith('someone')
  })

  it('계정은 읽기만 한다', async () => {
    expect((await call('account')).status).toBe(200)
    await expect(
      call('account', {
        method: 'DELETE',
        headers: {
          origin: 'http://localhost:3000',
          'x-csrf-token': session.csrf,
        },
      })
    ).rejects.toMatchObject({ status: 404 })
    expect(seen).toHaveLength(1)
  })

  it('204를 그대로 준다', async () => {
    answer = { status: 204, type: 'application/json', body: '' }
    const response = await call('cards/1', {
      method: 'DELETE',
      headers: {
        origin: 'http://localhost:3000',
        'x-csrf-token': session.csrf,
      },
    })
    expect(response.status).toBe(204)
  })

  it.each(['internal/collections', 'nothing', 'cards/%2E%2E/internal/stocks'])(
    '밖에 열지 않은 주소는 보내지 않는다: %s',
    async path => {
      await expect(call(path)).rejects.toMatchObject({ status: 404 })
      expect(seen).toHaveLength(0)
    }
  )
})
