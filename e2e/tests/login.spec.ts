import { randomUUID } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'
import { agree, approve } from './support'

// contracts/flows/1-login.yaml을 실제 브라우저로 따라간다. 소셜 로그인만 가짜다.

const PROVIDERS = [
  { id: 'google', button: 'Google로 계속하기' },
  { id: 'kakao', button: '카카오로 계속하기' },
  { id: 'naver', button: '네이버로 계속하기' },
] as const

/** 로그인하면 보던 화면으로 돌아오도록 주소를 들고 간다. */
const LOGIN_AGAIN = '/login?next=%2Fstocks'

async function goToProvider(page: Page, button: string) {
  // 로그인하지 않으면 첫 화면에 소개가 나온다.
  await page.goto('/')
  await page.getByRole('link', { name: '시작하기' }).click()
  await expect(page).toHaveURL('/login')
  await page.getByRole('link', { name: button }).click()
  await expect(page.getByRole('heading', { name: /^가짜/ })).toBeVisible()
}

for (const { id, button } of PROVIDERS)
  test(`${id}: 가입하고, 로그아웃하고, 다시 로그인한다`, async ({
    page,
    context,
  }) => {
    const person = randomUUID()
    const email = `${person}@example.com`
    await goToProvider(page, button)
    await approve(page, person, email)
    await agree(page)
    await expect(page).toHaveURL('/')
    await expect(page.getByText(email)).toBeVisible()

    // 브라우저가 가진 것은 읽을 수 없는 쿠키뿐이고, 토큰은 없다.
    const session = (await context.cookies()).find(
      cookie => cookie.name === 'stock-insight-session'
    )
    expect(session).toMatchObject({ httpOnly: true, sameSite: 'Lax' })
    expect(session?.value).toMatch(/^[\w-]{43}$/)
    expect(JSON.stringify(await context.storageState())).not.toContain('eyJ')

    await page.getByRole('button', { name: '계정 메뉴' }).click()
    await page.getByRole('menuitem', { name: '로그아웃' }).click()
    await expect(page.getByRole('link', { name: '시작하기' })).toBeVisible()
    await expect(page).toHaveURL('/')
    await page.goto('/stocks')
    await expect(page).toHaveURL(LOGIN_AGAIN)

    // 로그아웃하기 전의 쿠키를 되살려도 들어갈 수 없다.
    if (session) await context.addCookies([session])
    await page.goto('/stocks')
    await expect(page).toHaveURL(LOGIN_AGAIN)
    expect((await page.request.get('/api/v1/usage')).status()).toBe(401)

    await goToProvider(page, button)
    await approve(page, person, email)
    await expect(page).toHaveURL('/')
  })

test('access 토큰이 끝나도 로그인이 이어진다', async ({ page }) => {
  // AUTH_ACCESS_TOKEN_TTL=40s로 띄워야 뜻이 있다(README). web은 끝나기 30초 전부터 갱신한다.
  test.setTimeout(100_000)
  await goToProvider(page, '카카오로 계속하기')
  await approve(page, randomUUID())
  await agree(page)
  await expect(page.getByText('카카오 계정')).toBeVisible()
  // 갱신한 토큰도 끝날 만큼 기다려 두 번 이어서 갱신되는지 본다.
  for (let count = 0; count < 2; count++) {
    await page.waitForTimeout(25_000)
    await page.reload()
    await expect(page).toHaveURL('/')
    await expect(page.getByText('카카오 계정')).toBeVisible()
  }
})

test('공급자 화면에서 취소하면 로그인 화면으로 돌아온다', async ({ page }) => {
  await goToProvider(page, '카카오로 계속하기')
  await page.getByRole('button', { name: '취소' }).click()
  await expect(page).toHaveURL('/login?error=cancelled')
  await expect(page.getByText('로그인을 취소했어요')).toBeVisible()
})

test('지어낸 세션과 토큰은 거부된다', async ({ page, context, request }) => {
  await context.addCookies([
    {
      name: 'stock-insight-session',
      value: 'a'.repeat(43),
      url: 'http://localhost:3000',
    },
  ])
  await page.goto('/stocks')
  await expect(page).toHaveURL(LOGIN_AGAIN)

  const encode = (value: object) =>
    Buffer.from(JSON.stringify(value)).toString('base64url')
  const forged = `${encode({ alg: 'none' })}.${encode({
    iss: 'http://localhost:8081',
    aud: 'stock-insight-api',
    sub: randomUUID(),
    scope: ['openid'],
    exp: Math.floor(Date.now() / 1000) + 600,
  })}.`
  const response = await request.get('http://localhost:8080/api/v1/account', {
    headers: { Authorization: `Bearer ${forged}` },
  })
  expect(response.status()).toBe(401)
})
