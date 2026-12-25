import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { addInterest, addMarket } from './sample-data'
import { interestKey, saveCard, signUp } from './support'

// contracts/flows/5-discovery.yaml의 국내 종목 찾기를 화면에서 따라간다. 주가와 관심도는 지어낸 값이다.
// 키워드 찾기는 Claude를 부르므로 여기서 하지 않는다. 계산과 횟수는 discoveries.spec.ts가 본다.

test('키워드와 같이 움직인 종목을 찾아 저장한다', async ({ page }) => {
  test.setTimeout(150_000)
  const id = randomUUID().slice(0, 8)
  const keyword = `찾기 ${id}`
  const found = `예시 ${id}-0`
  await signUp(page)
  addMarket(id)
  const key = await interestKey(page, keyword)
  addInterest(id, key)
  await saveCard(page, {
    collection: 'KEYWORDS',
    interest_series_key: key,
    keyword_label: keyword,
  })
  await page.goto('/keywords')
  await page.getByRole('link', { name: keyword }).click()

  const row = page.getByRole('listitem').filter({ hasText: found })
  const save = page.getByRole('button', { name: `${found} 내 키워드에 저장` })

  await test.step('상세에서 들어가 찾기를 시작한다', async () => {
    await page.getByRole('link', { name: '관계 높은 종목 찾기' }).click()
    await expect(page.getByText('오늘 10번 할 수 있어요')).toBeVisible()
    await page.getByRole('button', { name: '찾기 시작' }).click()
    await expect(row).toContainText(
      '관심도가 오르면 같은 주에 주가도 올랐어요',
      { timeout: 60_000 }
    )
    await expect(row).toContainText('뚜렷함')
  })

  await test.step('1위의 차트가 처음부터 나온다', async () => {
    await expect(
      page.getByRole('heading', { name: `${keyword} × ${found}` })
    ).toBeVisible()
    await expect(
      page.getByRole('img', { name: `${keyword}, ${found}의 흐름` })
    ).toBeVisible()
  })

  await test.step('조건에 맞는 것이 없으면 풀 수 있다', async () => {
    await page.getByRole('button', { name: /^시장/ }).click()
    await page.getByRole('menuitemradio', { name: '코스닥' }).click()
    await expect(page.getByText('조건에 맞는 종목이 없어요')).toBeVisible()
    await page.getByRole('button', { name: '조건 모두 풀기' }).click()
    await expect(row).toBeVisible()
  })

  await test.step('"+"로 저장하고 다시 눌러 뺀다', async () => {
    await save.click()
    await expect(save).toHaveAttribute('aria-pressed', 'true')
    await save.click()
    await expect(page.getByText('내 키워드에서 뺐어요')).toBeVisible()
    await expect(save).toHaveAttribute('aria-pressed', 'false')
    await save.click()
    await expect(save).toHaveAttribute('aria-pressed', 'true')
  })

  await test.step('다시 들어오면 결과가 바로 나오고, 보관함에 카드가 있다', async () => {
    await page.reload()
    await expect(row).toBeVisible()
    await expect(save).toHaveAttribute('aria-pressed', 'true')
    await page.goto('/keywords')
    await expect(
      page.getByRole('article', { name: `${keyword} × ${found}` })
    ).toBeVisible()
    // 상대 없이 저장해 둔 카드에 붙으므로 카드는 하나다
    await expect(page.getByRole('article')).toHaveCount(1)
  })
})
