import { randomUUID } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'
import { addMarket } from './sample-data'
import { agree, approve, signUp, sql } from './support'

// 관리자만 쓰는 화면과 모두가 보는 공지. 공급원은 켜지 않는다.

async function userId(page: Page): Promise<string> {
  return (await (await page.request.get('/api/v1/account')).json()).user_id
}

async function login(page: Page, person: string) {
  await page.goto('/login')
  await page.getByRole('link', { name: '카카오로 계속하기' }).click()
  await approve(page, person)
}

/** 가입한 뒤 DB에서 관리자로 정하고, 새 토큰을 받으려고 다시 로그인한다. */
async function signUpAdmin(page: Page) {
  const person = randomUUID()
  await login(page, person)
  await agree(page)
  await expect(page.getByText('카카오 계정')).toBeVisible()
  sql(
    'auth',
    `update accounts set admin = true where id = '${await userId(page)}'`
  )
  await page.context().clearCookies()
  await login(page, person)
  await expect(page.getByRole('link', { name: '관리자' })).toBeVisible()
}

test('일반 사용자는 관리자 화면과 API를 쓸 수 없다', async ({ page }) => {
  await signUp(page)
  await expect(page.getByRole('link', { name: '관리자' })).toBeHidden()
  await page.goto('/admin/users')
  await expect(
    page.getByRole('heading', { name: '볼 수 없는 화면이에요' })
  ).toBeVisible()
  const token = await page
    .locator('meta[name=csrf-token]')
    .getAttribute('content')
  const headers = {
    'x-csrf-token': token ?? '',
    origin: 'http://localhost:3000',
  }
  const statuses = []
  for (const [method, path, data] of [
    ['GET', 'admin/accounts'],
    ['PUT', `admin/accounts/${await userId(page)}/suspension`],
    ['POST', 'admin/notices', { level: 'INFO', title: '몰래', body: '몰래' }],
    ['GET', `admin/card-counts?user_ids=${await userId(page)}`],
    ['GET', 'admin/prices/status'],
    ['POST', 'admin/prices/recollections', { source: 'US' }],
    ['GET', 'admin/interest/status'],
    ['GET', 'admin/discoveries/budget'],
  ] as const) {
    const response = await page.request.fetch(`/api/v1/${path}`, {
      method,
      headers,
      data,
    })
    statuses.push(`${path.split('?')[0]} ${response.status()}`)
  }
  expect(statuses.filter(status => !status.endsWith(' 403'))).toEqual([])
})

test('관리자가 쓴 공지는 배너로 뜨고, 안내는 닫으면 다른 기기에서도 뜨지 않는다', async ({
  page,
  browser,
}) => {
  const id = randomUUID().slice(0, 8)
  await signUpAdmin(page)
  const write = async (level: '안내' | '주의', title: string) => {
    await page.goto('/admin/notices')
    await page.getByRole('button', { name: '공지 쓰기' }).click()
    const dialog = page.getByRole('dialog', { name: '공지 쓰기' })
    await dialog.getByRole('radio', { name: level }).click()
    await dialog.getByLabel('제목').fill(title)
    await dialog.getByLabel('내용').fill('첫 줄\n둘째 줄')
    await dialog.getByLabel('배너로 띄우기').check()
    await dialog.getByRole('button', { name: '올리기' }).click()
    await expect(dialog).toBeHidden()
  }
  await write('안내', `새 소식 ${id}`)

  const reader = await browser.newContext({ baseURL: 'http://localhost:3000' })
  const visitor = await reader.newPage()
  const person = randomUUID()
  await login(visitor, person)
  await agree(visitor)
  const banner = visitor.getByRole('region', { name: '공지' })
  await expect(banner).toContainText(`새 소식 ${id}`)
  const saved = visitor.waitForResponse(/\/dismissal$/)
  await banner.getByRole('button', { name: '공지 닫기' }).click()
  await expect(banner).toBeHidden()
  expect((await saved).status()).toBe(204)
  await reader.clearCookies()
  await login(visitor, person)
  await visitor.getByRole('link', { name: '공지', exact: true }).click()
  await visitor.getByRole('link', { name: `새 소식 ${id}` }).click()
  await expect(visitor.getByText('둘째 줄')).toBeVisible()
  await expect(banner).toBeHidden()

  await write('주의', `점검 ${id}`)
  await visitor.goto('/')
  await expect(banner).toContainText(`점검 ${id}`)
  await expect(banner.getByRole('button')).toBeHidden()

  await page
    .getByRole('row', { name: new RegExp(`점검 ${id}`) })
    .getByRole('button', { name: /지우기/ })
    .click()
  await page.getByRole('dialog').getByRole('button', { name: '지우기' }).click()
  await expect(
    page.getByRole('row', { name: new RegExp(`점검 ${id}`) })
  ).toBeHidden()
  await visitor.reload()
  await expect(visitor.getByRole('heading', { level: 1 })).toBeVisible()
  await expect(banner).toBeHidden()
  await reader.close()
})

test('정지하면 바로 로그아웃되고, 풀 때까지 로그인할 수 없다', async ({
  page,
  browser,
}) => {
  await signUpAdmin(page)
  const other = await browser.newContext({ baseURL: 'http://localhost:3000' })
  const target = await other.newPage()
  const person = randomUUID()
  await login(target, person)
  await agree(target)
  await expect(target.getByText('카카오 계정')).toBeVisible()
  const id = await userId(target)

  await page.getByRole('link', { name: '관리자' }).click()
  await page.getByRole('link', { name: '사용자' }).click()
  await page.getByLabel('사용자 찾기').fill(id)
  const rows = page.getByRole('row')
  await expect(rows).toHaveCount(2)
  await expect(rows.last()).toContainText('0개')
  await rows.last().getByRole('button', { name: /정지$/ }).click()
  await page
    .getByRole('dialog')
    .getByRole('button', { name: '정지', exact: true })
    .click()
  await expect(
    rows.last().getByRole('button', { name: /정지 풀기$/ })
  ).toBeVisible()

  expect((await target.request.get('/api/v1/usage')).status()).toBe(401)
  await login(target, person)
  await expect(target.getByText('이용이 정지된 계정이에요')).toBeVisible()

  await rows
    .last()
    .getByRole('button', { name: /정지 풀기$/ })
    .click()
  await expect(rows.last()).toContainText('정상')
  await login(target, person)
  await expect(target.getByText('카카오 계정')).toBeVisible()
  await other.close()
})

test('관리자가 수집 상태를 보고 분할을 정한다', async ({ page }) => {
  test.setTimeout(60_000)
  const id = randomUUID().slice(0, 8)
  addMarket(id)
  const stock = `KR|${id}-1`
  sql(
    'market_data',
    `insert into splits (instrument_id, date, kind, from_quantity, to_quantity, source, state)
     select id, current_date - 100, 'UNKNOWN', 1, 2, 'FSC', 'REVIEW' from instruments where series_key = '${stock}'`
  )
  const firstPrice = () =>
    Number(
      sql(
        'market_data',
        `select round(p.close::numeric, 2) from prices p join instruments i on i.id = p.instrument_id
         where i.series_key = '${stock}' order by p.date limit 1`
      )
    )
  const before = firstPrice()

  await signUpAdmin(page)
  await page.getByRole('link', { name: '관리자' }).click()
  await expect(page.getByRole('row', { name: /국내 주가/ })).toContainText(
    '꺼짐'
  )
  await expect(page.getByRole('row', { name: /Google 관심도/ })).toContainText(
    '꺼짐'
  )
  await expect(
    page.getByRole('meter', { name: '네이버 데이터랩 예산' })
  ).toHaveAttribute('aria-valuetext', /\/ 50,000$/)

  await page.getByRole('link', { name: '분할 기록' }).click()
  await page.getByLabel('분할 기록 찾기').fill(`${id}-1`)
  const rows = page.getByRole('row')
  await expect(rows).toHaveCount(2)
  await expect(rows.last()).toContainText('확인 필요')
  await rows
    .last()
    .getByRole('button', { name: /맞아요$/ })
    .click()
  await expect(rows.last()).toContainText('반영됨')
  expect(firstPrice()).toBeCloseTo(before / 2, 1)

  await page.getByRole('button', { name: '직접 등록' }).click()
  const form = page.getByRole('dialog', { name: '분할 직접 등록' })
  await form.getByLabel('종목').fill(`${id}-1`)
  await form.getByRole('button', { name: `예시 ${id}-1 ${id}-1` }).click()
  await form.getByLabel(/^날짜/).fill('2026-09-01')
  await form.getByLabel(/^1주가 몇 주로/).fill('0.5')
  await form.getByRole('button', { name: '등록' }).click()
  await expect(form).toBeHidden()
  await expect(rows).toHaveCount(3)
  expect(firstPrice()).toBeCloseTo(before, 1)
})
