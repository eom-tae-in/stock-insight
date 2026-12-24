import { randomUUID } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'
import { addInterest, addMarket, moveThisWeek } from './sample-data'
import { interestKey, saveCard, signUp, sql } from './support'

// 메일을 켜고, 받고, 그만 받는다. 메일은 로컬의 가짜 우편함(Mailpit)이 받는다.

const MAILBOX = 'http://localhost:8025/api/v1'

type Mail = { readonly ID: string; readonly Text: string }

/** 이 주소로 온 메일을 새것부터 준다. */
async function mailsTo(page: Page, address: string): Promise<Mail[]> {
  const found = await page.request.get(
    `${MAILBOX}/search?query=${encodeURIComponent(`to:"${address}"`)}`
  )
  const { messages } = await found.json()
  return Promise.all(
    messages.map(async ({ ID }: Mail) =>
      (await page.request.get(`${MAILBOX}/message/${ID}`)).json()
    )
  )
}

function link(mail: Mail | undefined, path: string) {
  const url = mail?.Text.match(
    new RegExp(`http://localhost:3000${path}\\?token=[\\w-]+`)
  )
  if (!url) throw new Error(`메일에 ${path} 링크가 없다`)
  return url[0]
}

test('주간 요약 메일을 켜고, 이번 주 변화를 받고, 로그인 없이 끈다', async ({
  page,
  browser,
}) => {
  test.setTimeout(120_000)
  const id = randomUUID().slice(0, 8)
  const keyword = `반도체 ${id}`
  const address = `${id}@example.com`
  await signUp(page)
  addMarket(id)
  const key = await interestKey(page, keyword)
  addInterest(id, key)
  moveThisWeek(id, key)
  await saveCard(page, {
    collection: 'KEYWORDS',
    interest_series_key: key,
    keyword_label: keyword,
    stock_series_key: `KR|${id}-0`,
  })
  const toggle = page.getByRole('switch', { name: '주간 요약 메일' })
  const other = await browser.newContext()
  const phone = await other.newPage()

  await test.step('카드를 저장하면 홈에서 권하고, 설정에서 켠다', async () => {
    await page.goto('/')
    await page
      .getByRole('complementary', { name: '주간 요약 메일' })
      .getByRole('link', { name: '켜기' })
      .click()
    await expect(toggle).not.toBeChecked()
    await toggle.click()
    await page.getByLabel('메일 주소').fill(address)
    await page.getByRole('button', { name: '확인 메일 보내기' }).click()
    await expect(page.getByText(/확인 메일을 보냈어요/)).toBeVisible()
  })

  await test.step('로그인하지 않은 기기에서 확인한다', async () => {
    const [mail] = await mailsTo(page, address)
    await phone.goto(link(mail, '/mail/confirm'))
    await phone.getByRole('button', { name: '메일 받기' }).click()
    await expect(
      phone.getByRole('heading', { name: '메일을 켰어요' })
    ).toBeVisible()
    await page.reload()
    await expect(page.getByText(`${address}로 보내요`)).toBeVisible()
  })

  await test.step('홈과 같은 변화를 한 번만 보낸다', async () => {
    // 이번 주에 켠 사람은 다음 주부터 받으므로 지난주에 켠 것으로 바꾼다.
    sql(
      'analysis',
      `update weekly_mails set confirmed_at = now() - interval '8 days' where address = '${address}'`
    )
    await expect
      .poll(async () => (await mailsTo(page, address)).length, {
        timeout: 30_000,
      })
      .toBe(2)
    const [mail] = await mailsTo(page, address)
    await page.goto('/')
    const change = page
      .getByRole('region', { name: '이번 주에 달라진 것' })
      .getByText(/1년 전보다 .+% 높고, .+ 13주 평균보다 .+% 아래예요/)
    expect(mail?.Text).toContain(await change.textContent())
    await page.waitForTimeout(6_000) // 다음 발송 차례까지
    expect(await mailsTo(page, address)).toHaveLength(2)
  })

  await test.step('메일의 링크로 끈다', async () => {
    const [mail] = await mailsTo(page, address)
    await phone.goto(link(mail, '/mail/unsubscribe'))
    await phone.getByRole('button', { name: '그만 받기' }).click()
    await expect(
      phone.getByRole('heading', { name: '메일을 껐어요' })
    ).toBeVisible()
    await page.goto('/settings')
    await expect(toggle).toBeEnabled()
    await expect(toggle).not.toBeChecked()
    expect(
      sql(
        'analysis',
        `select count(*) from weekly_mails where address = '${address}'`
      )
    ).toBe('0')
  })
  await other.close()
})
