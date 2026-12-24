import { randomUUID } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'

// contracts/flows/1-login.yaml을 실제 브라우저로 따라간다. 소셜 로그인만 가짜다.

const PROVIDERS = [
  { id: 'google', button: 'Google로 로그인' },
  { id: 'kakao', button: '카카오로 로그인' },
  { id: 'naver', button: '네이버로 로그인' },
] as const

async function goToProvider(page: Page, button: string) {
  await page.goto('/')
  await expect(page).toHaveURL('/login')
  await page.getByRole('link', { name: button }).click()
  await expect(page.getByRole('heading', { name: /^가짜/ })).toBeVisible()
}

async function approve(page: Page, id: string, email = '') {
  await page.getByLabel('사용자 번호').fill(id)
  await page.getByLabel('이메일').fill(email)
  await page.getByRole('button', { name: '동의하고 계속하기' }).click()
}

async function agree(page: Page) {
  await expect(page.getByRole('heading', { name: '가입 동의' })).toBeVisible()
  await page.getByLabel(/이용약관/).check()
  await page.getByLabel(/개인정보처리방침/).check()
  await page.getByLabel(/만 14세 이상/).check()
  await page.getByRole('button', { name: '동의하고 가입하기' }).click()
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
    await expect(page).toHaveURL('/trends-jobs')
    await expect(page.getByText(email)).toBeVisible()

    // 브라우저가 가진 것은 읽을 수 없는 쿠키뿐이고, 토큰은 없다.
    const session = (await context.cookies()).find(
      cookie => cookie.name === 'stock-insight-session'
    )
    expect(session).toMatchObject({ httpOnly: true, sameSite: 'Lax' })
    expect(session?.value).toMatch(/^[\w-]{43}$/)
    expect(JSON.stringify(await context.storageState())).not.toContain('eyJ')

    await page.getByRole('button', { name: '로그아웃' }).click()
    await expect(page).toHaveURL('/login')
    await page.goto('/trends-jobs')
    await expect(page).toHaveURL('/login')

    // 로그아웃하기 전의 쿠키를 되살려도 들어갈 수 없다.
    if (session) await context.addCookies([session])
    await page.goto('/trends-jobs')
    await expect(page).toHaveURL('/login')

    await goToProvider(page, button)
    await approve(page, person, email)
    await expect(page).toHaveURL('/trends-jobs')
  })

test('access 토큰이 끝나도 로그인이 이어진다', async ({ page }) => {
  // AUTH_ACCESS_TOKEN_TTL=40s로 띄워야 뜻이 있다(README). web은 끝나기 30초 전부터 갱신한다.
  test.setTimeout(100_000)
  await goToProvider(page, '카카오로 로그인')
  await approve(page, randomUUID())
  await agree(page)
  await expect(page.getByText('카카오 계정')).toBeVisible()
  // 갱신한 토큰도 끝날 만큼 기다려 두 번 이어서 갱신되는지 본다.
  for (let count = 0; count < 2; count++) {
    await page.waitForTimeout(25_000)
    await page.reload()
    await expect(page).toHaveURL('/trends-jobs')
    await expect(page.getByText('카카오 계정')).toBeVisible()
  }
})

test('공급자 화면에서 취소하면 로그인 화면으로 돌아온다', async ({ page }) => {
  await goToProvider(page, '카카오로 로그인')
  await page.getByRole('button', { name: '취소' }).click()
  await expect(page).toHaveURL('/login?error=cancelled')
  await expect(page.getByText('로그인을 취소했어요.')).toBeVisible()
})

test('지어낸 세션과 토큰은 거부된다', async ({ page, context, request }) => {
  await context.addCookies([
    {
      name: 'stock-insight-session',
      value: 'a'.repeat(43),
      url: 'http://localhost:3000',
    },
  ])
  await page.goto('/trends-jobs')
  await expect(page).toHaveURL('/login')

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
