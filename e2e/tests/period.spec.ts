import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { addInterest, addMarket } from './sample-data'
import { interestKey, saveCard, signUp } from './support'

// contracts/flows/4-period.yaml을 화면에서 따라간다. 주가와 관심도는 지어낸 값이다.

/** 오늘에서 며칠 전. 화면에 치는 여덟 자리 모양 */
const daysAgo = (days: number) =>
  new Date(Date.now() + 9 * 3_600_000 - days * 86_400_000)
    .toISOString()
    .slice(0, 10)
    .replaceAll('-', '')
const dashed = (date: string) =>
  `${date.slice(0, 4)}-${date.slice(4, 6)}-${date.slice(6)}`

test('기간을 직접 입력하고, 일 보기와 근거의 기간을 바꾼다', async ({
  page,
}) => {
  test.setTimeout(120_000)
  const id = randomUUID().slice(0, 8)
  const keyword = `기간 ${id}`
  await signUp(page)
  addMarket(id)
  const key = await interestKey(page, keyword)
  addInterest(id, key)
  await saveCard(page, {
    collection: 'STOCKS',
    interest_series_key: key,
    keyword_label: keyword,
    stock_series_key: `KR|${id}-0`,
  })
  await page.goto('/stocks')
  await page.getByRole('link', { name: `예시 ${id}-0 × ${keyword}` }).click()
  const chart = page.getByRole('img', { name: /의 흐름$/ })
  await expect(chart).toBeVisible()
  const sentence = page.getByText('관심도가 오르면 같은 주에 주가도 올랐어요')
  await expect(sentence).toBeVisible({ timeout: 60_000 })

  const start = page.getByLabel('시작일', { exact: true })
  const end = page.getByLabel('종료일', { exact: true })
  const apply = page.getByRole('button', { name: '적용' })

  await test.step('틀린 날짜는 이유를 알려 준다', async () => {
    await page.getByRole('button', { name: '기간 직접 입력' }).click()
    for (const [from, to, message] of [
      ['202503', daysAgo(1), '20250301처럼 8자리로 입력해 주세요'],
      ['20250230', daysAgo(1), '없는 날짜예요'],
      ['20150101', daysAgo(1), '최근 5년 안에서 골라 주세요'],
      [daysAgo(10), daysAgo(30), '시작일이 종료일보다 앞서야 해요'],
      [daysAgo(3), daysAgo(1), '1주 이상으로 골라 주세요'],
    ]) {
      await start.fill(from)
      await end.fill(to)
      await apply.click()
      await expect(page.getByRole('alert').getByText(message)).toBeVisible()
    }
  })

  await test.step('맞는 기간은 서버를 다시 부르지 않고 바로 그린다', async () => {
    const from = daysAgo(300)
    const to = daysAgo(100)
    await start.fill(from)
    // 다 치고 Tab을 누르면 달력 단추를 건너 종료일로 간다
    await start.press('Tab')
    await expect(end).toBeFocused()
    await expect(start).toHaveValue(
      `${from.slice(0, 4)}.${from.slice(4, 6)}.${from.slice(6)}`
    )
    await end.fill(to)
    const calls: string[] = []
    page.on('request', request => {
      if (/(price|interest)-series/.test(request.url()))
        calls.push(request.url())
    })
    await apply.click()
    await expect(page).toHaveURL(
      new RegExp(`from=${dashed(from)}&to=${dashed(to)}`)
    )
    await expect(start).toBeHidden()
    await expect(chart).toBeVisible()
    expect(calls).toEqual([])
    page.removeAllListeners('request')
  })

  await test.step('일 보기로 바꾸면 최근 6개월을 보여 준다', async () => {
    await page.getByRole('radio', { name: '일', exact: true }).click()
    await expect(
      page.getByRole('radio', { name: '6개월', exact: true })
    ).toBeChecked()
    await expect(chart).toBeVisible()
    await page.getByRole('radio', { name: '5년', exact: true }).click()
    await expect(page.getByText(/진한 선은 7일 평균/)).toBeVisible()
  })

  await test.step('근거의 분석 기간을 바꿔도 카드의 문장은 그대로다', async () => {
    await page.getByRole('button', { name: '근거 보기' }).click()
    const periods = page.getByRole('radiogroup', { name: '분석 기간' })
    await expect(periods.getByRole('radio', { name: '1년' })).toBeChecked()
    const answered = page.waitForResponse(
      response =>
        response.url().includes('/relations/evidence') &&
        response.url().includes('from=')
    )
    await periods.getByRole('radio', { name: '6개월' }).click()
    expect((await answered).status()).toBe(200)
    await expect(page.getByText('26주', { exact: true })).toBeVisible()
    await expect(sentence).toBeVisible()
  })
})
