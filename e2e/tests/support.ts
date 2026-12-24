import { execFileSync } from 'node:child_process'
import { createHash, randomBytes, randomUUID } from 'node:crypto'
import { expect, type APIRequestContext, type Page } from '@playwright/test'

// 여러 검사가 함께 쓰는 로그인과 DB 도구. 로컬과 자동 검사에서만 쓴다.

const AUTH = 'http://localhost:8081'
const GATEWAY = 'http://localhost:8080'
const CALLBACK = 'http://localhost:3000/api/auth/oidc/callback'

export function compose(...args: string[]) {
  return execFileSync(
    'docker',
    ['compose', '-f', '../infra/local/compose.yaml', ...args],
    { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }
  ).trim()
}

export function sql(database: string, query: string) {
  return compose(
    ...['exec', '-T', 'postgres', 'psql', '-U', 'postgres'],
    ...['-d', database, '-v', 'ON_ERROR_STOP=1', '-qAtc', query]
  )
}

export async function approve(page: Page, id: string, email = '') {
  await page.getByLabel('사용자 번호').fill(id)
  await page.getByLabel('이메일').fill(email)
  await page.getByRole('button', { name: '동의하고 계속하기' }).click()
}

export async function agree(page: Page) {
  await expect(page.getByRole('heading', { name: '가입 동의' })).toBeVisible()
  await page.getByLabel(/이용약관/).check()
  await page.getByLabel(/개인정보처리방침/).check()
  await page.getByLabel(/만 14세 이상/).check()
  await page.getByRole('button', { name: '동의하고 가입하기' }).click()
}

/** 화면에서 새로 가입한다. */
export async function signUp(page: Page) {
  await page.goto('/login')
  await page.getByRole('link', { name: '카카오로 계속하기' }).click()
  await approve(page, randomUUID())
  await agree(page)
  await expect(page.getByText('카카오 계정')).toBeVisible()
}

/** 로그인한 브라우저의 세션으로 키워드의 시계열 키를 받는다. */
export async function interestKey(page: Page, keyword: string) {
  const query = new URLSearchParams({ provider: 'NAVER', keyword })
  const response = await page.request.get(`/api/v1/interest-keys?${query}`)
  expect(response.status()).toBe(200)
  return (await response.json()).series_key as string
}

/** 로그인한 브라우저의 세션으로 카드를 저장한다. */
export async function saveCard(page: Page, card: object) {
  const token = await page
    .locator('meta[name=csrf-token]')
    .getAttribute('content')
  const response = await page.request.post('/api/v1/cards', {
    data: card,
    headers: { 'x-csrf-token': token ?? '', origin: 'http://localhost:3000' },
  })
  expect(response.status()).toBe(201)
}

/** 가입하고 토큰을 직접 받은 사용자. 토큰이 짧으므로 요청마다 새로 받는다. */
export class User {
  private constructor(
    private readonly request: APIRequestContext,
    private refreshToken: string
  ) {}

  static async signUp(page: Page) {
    const verifier = randomBytes(32).toString('base64url')
    await page.goto(
      `${AUTH}/oauth2/authorize?${new URLSearchParams({
        response_type: 'code',
        client_id: 'web',
        redirect_uri: CALLBACK,
        scope: 'openid',
        state: randomUUID(),
        nonce: randomUUID(),
        provider: 'kakao',
        code_challenge: createHash('sha256')
          .update(verifier)
          .digest('base64url'),
        code_challenge_method: 'S256',
      })}`
    )
    await page.getByLabel('사용자 번호').fill(randomUUID())
    await page.getByRole('button', { name: '동의하고 계속하기' }).click()
    await page.getByLabel(/이용약관/).check()
    await page.getByLabel(/개인정보처리방침/).check()
    await page.getByLabel(/만 14세 이상/).check()
    // web은 자기가 시작한 로그인이 아니면 코드를 쓰지 않고 돌려보내므로, 지나가는 코드를 여기서 쓴다.
    // 리다이렉트로 온 요청은 page.route로 가로챌 수 없다.
    const callback = page.waitForRequest(request =>
      request.url().startsWith(CALLBACK)
    )
    await page.getByRole('button', { name: '동의하고 가입하기' }).click()
    const code = new URL((await callback).url()).searchParams.get('code')
    expect(code).not.toBeNull()
    const tokens = await User.tokens(page.request, {
      grant_type: 'authorization_code',
      code: code ?? '',
      redirect_uri: CALLBACK,
      code_verifier: verifier,
    })
    return new User(page.request, tokens.refresh_token)
  }

  private static async tokens(
    request: APIRequestContext,
    form: Record<string, string>
  ) {
    const secret = process.env.AUTH_WEB_CLIENT_SECRET ?? 'local-web'
    const response = await request.post(`${AUTH}/oauth2/token`, {
      form,
      headers: {
        Authorization: `Basic ${Buffer.from(`web:${secret}`).toString('base64')}`,
      },
    })
    expect(response.status()).toBe(200)
    return response.json()
  }

  async send(method: string, path: string, data?: object) {
    const tokens = await User.tokens(this.request, {
      grant_type: 'refresh_token',
      refresh_token: this.refreshToken,
    })
    this.refreshToken = tokens.refresh_token
    const response = await this.request.fetch(`${GATEWAY}${path}`, {
      method,
      data,
      headers: { Authorization: `Bearer ${tokens.access_token}` },
    })
    const text = await response.text()
    return { status: response.status(), body: text ? JSON.parse(text) : null }
  }
}
