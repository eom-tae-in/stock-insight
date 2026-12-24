import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { addInterest, addMarket } from './sample-data'
import { signUp } from './support'

// contracts/flows/2-save-card.yaml을 화면에서 따라간다. 주가와 관심도는 지어낸 값이다.

test('검색해서 고르고, 짝을 지어 저장하고, 지운다', async ({ page }) => {
  test.setTimeout(120_000)
  const id = randomUUID().slice(0, 8)
  const keyword = `반도체 ${id}`
  const stock = `예시 ${id}-0`
  await signUp(page)
  await expect(page.getByText('아직 저장한 종목이 없어요')).toBeVisible()

  addMarket(id)
  const query = new URLSearchParams({ provider: 'NAVER', keyword })
  const resolved = await page.request.get(`/api/v1/interest-keys?${query}`)
  addInterest(id, (await resolved.json()).series_key)

  await test.step('⌘K로 종목을 찾아 저장 전 화면을 본다', async () => {
    await page.keyboard.press('ControlOrMeta+k')
    await page.getByRole('combobox').fill(`${id}-0`)
    await expect(page.getByRole('option', { name: stock })).toBeVisible()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: stock })).toBeVisible()
    await expect(page.getByText('13주 이동평균')).toBeVisible()
    await expect(
      page.getByRole('img', { name: `${stock}의 흐름` })
    ).toBeVisible()
  })

  await test.step('함께 볼 키워드를 골라 저장한다', async () => {
    await page.getByRole('button', { name: '내 종목에 저장' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('키워드 검색').fill(keyword)
    await dialog.getByRole('option', { name: /네이버/ }).click()
    await dialog.getByRole('button', { name: '저장', exact: true }).click()
    await expect(page).toHaveURL('/stocks')
  })

  const card = page.getByRole('article', { name: `${stock} × ${keyword}` })
  await test.step('카드에 관계 문장과 차트가 나온다', async () => {
    await expect(
      card.getByText('관심도가 오르면 같은 주에 주가도 올랐어요')
    ).toBeVisible({ timeout: 60_000 })
    await expect(card.getByText('뚜렷함')).toBeVisible()
    await expect(card.getByRole('img')).toBeVisible()
    await expect(page.getByText('국내 1/100')).toBeVisible()
    // 두 보관함은 서로 독립이다.
    await page
      .getByRole('link', { name: /내 키워드/ })
      .first()
      .click()
    await expect(page.getByText('아직 저장한 키워드가 없어요')).toBeVisible()
    await page.goBack()
  })

  await test.step('지우면 사라진다', async () => {
    await card.getByRole('button', { name: /카드 메뉴/ }).click()
    await page.getByRole('menuitem', { name: '카드 지우기' }).click()
    await page.getByRole('button', { name: '지우기' }).click()
    await expect(page.getByText('아직 저장한 종목이 없어요')).toBeVisible()
  })
})

test('상대 없이 저장한 카드에 나중에 짝을 붙인다', async ({ page }) => {
  test.setTimeout(120_000)
  const id = randomUUID().slice(0, 8)
  const keyword = `단독 ${id}`
  await signUp(page)
  addMarket(id)
  const query = new URLSearchParams({ provider: 'NAVER', keyword })
  const resolved = await page.request.get(`/api/v1/interest-keys?${query}`)
  addInterest(id, (await resolved.json()).series_key)

  await page.goto(`/preview/keyword?${query}`)
  await page.getByRole('button', { name: '내 키워드에 저장' }).click()
  await page.getByRole('button', { name: '종목 없이 저장' }).click()
  await expect(page).toHaveURL('/keywords')

  await page.getByRole('button', { name: '함께 볼 종목 고르기' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('종목 검색').fill(`${id}-0`)
  await dialog.getByRole('option', { name: `예시 ${id}-0` }).click()
  await dialog.getByRole('button', { name: '저장', exact: true }).click()
  await expect(
    page.getByRole('article', { name: `${keyword} × 예시 ${id}-0` })
  ).toBeVisible()
})
