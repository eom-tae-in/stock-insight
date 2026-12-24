import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { addInterest, addMarket } from './sample-data'
import { interestKey, saveCard, signUp, sql } from './support'

// 첫 방문부터 이번 주 변화까지. 주가와 관심도, 다른 사용자의 저장은 지어낸 값이다.

/** 최근 13주의 관심도는 세 배로 올리고, 마지막 두 주의 주가는 반으로 내린다. */
function moveThisWeek(id: string, key: string) {
  sql(
    'trend_data',
    `update revisions set "values" = (
       select array_agg(case when n > cardinality("values") - 100 then value else value / 3 end order by n)
       from unnest("values") with ordinality made (value, n)
     ) where series_id = (select id from series where series_key = '${key}')`
  )
  sql(
    'market_data',
    `update prices set open = open / 2, high = high / 2, low = low / 2, close = close / 2
     where date > current_date - 14
       and instrument_id = (select id from instruments where ticker = '${id}-0')`
  )
}

test('로그인하지 않아도 소개와 예시를 본다', async ({ page }) => {
  await page.goto('/')
  await expect(
    page.getByRole('heading', { name: /같이 움직였을까요/ })
  ).toBeVisible()
  await page.getByRole('link', { name: '예시 둘러보기' }).click()
  await expect(page.getByText('1 / 3')).toBeVisible()
  await expect(page.getByText(/지어낸 예시 데이터예요/)).toBeVisible()
  await page.getByRole('button', { name: '다음' }).click()
  await expect(
    page.getByText('관심도가 오르면 2주 뒤 주가도 올랐어요')
  ).toBeVisible()
  await page.getByRole('button', { name: '다음' }).click()
  await expect(
    page.getByRole('img', { name: '삼성전자, 반도체, HBM, 공매도의 예시 차트' })
  ).toBeVisible()
  await page.getByRole('link', { name: '시작하기' }).click()
  await expect(page).toHaveURL('/login')
})

test('첫 방문에서 시작해 이번 주 변화를 보고, 근거 보기의 조건을 기억한다', async ({
  page,
}) => {
  test.setTimeout(150_000)
  const id = randomUUID().slice(0, 8)
  const keyword = `반도체 ${id}`
  const stock = `예시 ${id}-0`
  const others = Array.from({ length: 5 }, () => randomUUID())
  await signUp(page)
  await expect(
    page.getByRole('heading', { name: '궁금한 키워드나 종목을 검색해 보세요' })
  ).toBeVisible()

  addMarket(id)
  const key = await interestKey(page, keyword)
  addInterest(id, key)
  moveThisWeek(id, key)
  const card = {
    interest_series_key: key,
    keyword_label: keyword,
    stock_series_key: `KR|${id}-0`,
  }
  await saveCard(page, { collection: 'KEYWORDS', ...card })
  await saveCard(page, { collection: 'STOCKS', ...card })

  try {
    await test.step('두 보관함에 같은 쌍이 있어도 변화는 한 번만 나온다', async () => {
      sql(
        'analysis',
        `insert into cards (id, user_id, collection, interest_key, keyword_label, version, created_at)
         select gen_random_uuid(), person::uuid, 'KEYWORDS', '${key}', '남이 적은 표기', 1, now()
         from unnest(array['${others.join("','")}']) person`
      )
      await page.goto('/')
      const changes = page.getByRole('region', { name: '이번 주에 달라진 것' })
      await expect(changes.getByRole('article')).toHaveCount(1)
      await expect(changes.getByText('관심↑ 주가↓')).toBeVisible()
      await expect(
        changes.getByText(/1년 전보다 .+% 높고, .+ 13주 평균보다 .+% 아래예요/)
      ).toBeVisible()
    })

    await test.step('많이 저장한 키워드가 이름만 나온다', async () => {
      const popular = page.getByRole('region', { name: '요즘 많이 보는 것' })
      await expect(
        popular.getByRole('link', { name: keyword }).first()
      ).toBeVisible()
      await expect(popular.getByText('남이 적은 표기')).toHaveCount(0)
    })
  } finally {
    sql(
      'analysis',
      `delete from cards where user_id = any (array['${others.join("','")}']::uuid[])`
    )
  }

  await test.step('근거 보기의 조건을 기본으로 정하면 다시 열어도 그대로다', async () => {
    await page.getByRole('link', { name: `${stock} × ${keyword}` }).click()
    const open = page.getByRole('button', { name: '근거 보기' })
    await expect(open).toBeVisible({ timeout: 60_000 })
    await open.click()
    const setting = page.getByRole('switch', { name: '이 설정을 기본으로' })
    await expect(setting).not.toBeChecked()
    await page.getByRole('radio', { name: '절대' }).click()
    await setting.click()
    await expect(setting).toBeChecked()

    await page.reload()
    await open.click()
    await expect(page.getByRole('radio', { name: '절대' })).toBeChecked()
    await expect(setting).toBeChecked()
    await page.getByRole('radio', { name: '시장 대비' }).click()
    await expect(setting).not.toBeChecked()
  })
})
