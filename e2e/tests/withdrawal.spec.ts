import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { compose, interestKey, saveCard, signUp, sql } from './support'

// 가입할 때 보는 약관과, 탈퇴하면 두 서비스와 세션에서 모두 지워지는 것을 본다.

const rowsOf = (userId: string) =>
  sql(
    'analysis',
    `select (select count(*) from cards where user_id = '${userId}')
          + (select count(*) from daily_usage where user_id = '${userId}')
          + (select count(*) from evidence_defaults where user_id = '${userId}')`
  )

test('약관은 로그인하지 않아도 보이고, 동의한 버전과 같다', async ({
  page,
}) => {
  await page.goto('/login')
  await page.getByRole('link', { name: '개인정보처리방침' }).click()
  await expect(
    page.getByRole('heading', { name: '개인정보처리방침' })
  ).toBeVisible()
  await page.getByRole('link', { name: '이용약관' }).click()
  await expect(page.getByRole('heading', { name: '이용약관' })).toBeVisible()
  const shown = await page.getByText(/^버전 /).textContent()

  await signUp(page)
  const { user_id } = await (await page.request.get('/api/v1/account')).json()
  const agreed = sql(
    'auth',
    `select terms_version from accounts where id = '${user_id}'`
  )
  expect(shown).toBe(`버전 ${agreed}`)
})

test('탈퇴하면 모든 기기에서 로그아웃되고, analysis가 멈춰 있어도 나중에 지워진다', async ({
  page,
  browser,
}) => {
  test.setTimeout(150_000)
  await signUp(page)
  const { user_id } = await (await page.request.get('/api/v1/account')).json()
  const keyword = `탈퇴 ${randomUUID().slice(0, 8)}`
  await saveCard(page, {
    collection: 'KEYWORDS',
    interest_series_key: await interestKey(page, keyword),
    keyword_label: keyword,
  })
  expect(rowsOf(user_id)).not.toBe('0')

  await page.goto('/')
  await page.getByRole('link', { name: '설정' }).click()
  await expect(page.getByText('카카오', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '탈퇴하기' }).click()
  const dialog = page.getByRole('dialog', { name: '정말 탈퇴할까요?' })
  await expect(dialog.getByText(/카드 1개와 설정을/)).toBeVisible()
  await dialog.getByRole('button', { name: '취소' }).click()
  await expect(dialog).toBeHidden()
  await page.getByRole('button', { name: '탈퇴하기' }).click()

  const cookies = await page.context().cookies()
  compose('stop', 'analysis')
  try {
    await dialog.getByRole('button', { name: '탈퇴하기' }).click()
    await expect(page).toHaveURL('/login?notice=withdrawn')
    await expect(page.getByText('탈퇴했어요')).toBeVisible()
    expect(
      sql('auth', `select count(*) from accounts where id = '${user_id}'`)
    ).toBe('0')
    expect(rowsOf(user_id)).not.toBe('0')
  } finally {
    compose('start', 'analysis')
  }

  // 지우기 전의 쿠키를 되살려도 들어갈 수 없다.
  const old = await browser.newContext({ baseURL: 'http://localhost:3000' })
  await old.addCookies(cookies)
  expect((await old.request.get('/api/v1/usage')).status()).toBe(401)
  await old.close()

  await expect
    .poll(() => rowsOf(user_id), { timeout: 100_000, intervals: [2_000] })
    .toBe('0')
})
