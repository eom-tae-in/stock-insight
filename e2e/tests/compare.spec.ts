import { randomUUID } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { expect, test } from '@playwright/test'
import { addInterest, addMarket } from './sample-data'
import { interestKey, saveCard, signUp } from './support'

// contracts/flows/3-compare.yaml을 화면에서 따라간다. 주가와 관심도는 지어낸 값이다.

test('저장한 카드에 종목을 붙여 보고, 링크로 다시 열고, 파일로 저장한다', async ({
  page,
  browser,
}) => {
  test.setTimeout(150_000)
  const id = randomUUID().slice(0, 8)
  const keyword = `반도체 ${id}`
  const stock = `예시 ${id}-0`
  const other = `예시 ${id}-1`
  await signUp(page)
  addMarket(id)
  const key = await interestKey(page, keyword)
  addInterest(id, key)
  await saveCard(page, {
    collection: 'KEYWORDS',
    interest_series_key: key,
    keyword_label: keyword,
    stock_series_key: `KR|${id}-0`,
  })

  await test.step('카드를 열면 두 선과 관계 문장이 나온다', async () => {
    await page.goto('/keywords')
    await page.getByRole('link', { name: `${keyword} × ${stock}` }).click()
    await expect(page.getByRole('heading', { name: keyword })).toBeVisible()
    await expect(
      page.getByRole('img', { name: `${keyword}, ${stock}의 흐름` })
    ).toBeVisible()
    await expect(
      page.getByText('관심도가 오르면 같은 주에 주가도 올랐어요')
    ).toBeVisible({ timeout: 60_000 })
  })

  const viewed = page.waitForResponse(
    response =>
      response.url().endsWith('/api/v1/series-views') &&
      (response.request().postData() ?? '').includes(`KR|${id}-1`)
  )
  await test.step('종목을 하나 더 붙이면 첫날을 100으로 맞춘다', async () => {
    await page.getByRole('button', { name: '함께 보기' }).click()
    await page
      .getByRole('combobox', { name: /함께 볼/ })
      .or(page.getByLabel('함께 볼 종목이나 키워드 검색'))
      .first()
      .fill(`${id}-1`)
    await page
      .getByRole('option', { name: other, exact: false })
      .first()
      .click()
    await expect(
      page.getByText('주가는 기간 첫날을 100으로 맞춰 비교해요.')
    ).toBeVisible()
    expect((await viewed).status()).toBe(204)
  })

  await test.step('나열해서 보고, 링크를 새 창에서 그대로 연다', async () => {
    await page.getByRole('radio', { name: '나열해서 보기' }).click()
    const url = page.url()
    const again = await page.context().newPage()
    await again.goto(url)
    await expect(
      again.getByRole('img', { name: `${keyword}, ${stock}, ${other}의 흐름` })
    ).toBeVisible()
    await expect(
      again.getByRole('radio', { name: '나열해서 보기' })
    ).toBeChecked()
    await again.close()

    // 로그인하지 않은 사람은 볼 수 없다.
    const stranger = await browser.newPage()
    await stranger.goto(url)
    await expect(stranger).toHaveURL(/\/login/)
    await stranger.close()
  })

  await test.step('이미지와 Excel로 저장한다', async () => {
    const menu = page.getByRole('button', { name: '내보내기' })
    await menu.click()
    await page.getByRole('menuitem', { name: /이미지로 저장/ }).click()
    const image = page.waitForEvent('download')
    await page.getByRole('link', { name: '저장', exact: true }).click()
    const png = await readFile(await (await image).path())
    expect(png.subarray(1, 4).toString()).toBe('PNG')

    await menu.click()
    const sheet = page.waitForEvent('download')
    await page.getByRole('menuitem', { name: /Excel로 저장/ }).click()
    const xlsx = await readFile(await (await sheet).path())
    expect(xlsx.subarray(0, 2).toString()).toBe('PK')
  })

  await test.step('붙인 것을 빼도 카드는 그대로다', async () => {
    await page.getByRole('button', { name: `${other} 빼기` }).click()
    await expect(
      page.getByRole('img', { name: `${keyword}, ${stock}의 흐름` })
    ).toBeVisible()
    await page.goto('/keywords')
    await expect(page.getByRole('article')).toHaveCount(1)
  })
})
