import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { compose, User } from './support'
import { addInterest, addMarket } from './sample-data'

// 찾기 요청이 analysis를 거쳐 insight에서 실제로 계산되는지 본다. 화면을 거치지 않고 api-gateway를 바로 부른다.

test('관심도와 함께 움직인 국내 종목을 찾는다', async ({ page }) => {
  test.setTimeout(120_000)
  const user = await User.signUp(page)
  const id = randomUUID().slice(0, 8)
  const query = new URLSearchParams({
    provider: 'NAVER',
    keyword: `찾기 ${id}`,
  })
  const resolved = await user.send('GET', `/api/v1/interest-keys?${query}`)
  const base = resolved.body.series_key as string
  addMarket(id)
  addInterest(id, base)

  const request = (target: string, key: string) =>
    user.send('POST', '/api/v1/discovery-requests', {
      base_series_key: key,
      target,
    })
  const started = await request('KR_STOCK', base)
  expect(started.status).toBe(202)
  expect(started.body.charged).toBe(true)
  const path = `/api/v1/discoveries/${started.body.discovery_id}`

  await expect
    .poll(async () => (await user.send('GET', path)).body.state, {
      timeout: 60_000,
    })
    .toBe('SUCCEEDED')
  const results = await user.send('GET', `${path}/results`)
  expect(results.status).toBe(200)
  expect(results.body.items[0]).toMatchObject({
    rank: 1,
    series_key: `KR|${id}-0`,
    stock: { ticker: `${id}-0`, market: 'KOSPI' },
    relation: { verdict: 'CLEAR', direction: 'SAME', lag_weeks: 0 },
  })

  await test.step('다시 찾으면 있던 결과를 주고 횟수를 쓰지 않는다', async () => {
    const again = await request('KR_STOCK', base)
    expect(again.body).toMatchObject({
      discovery_id: started.body.discovery_id,
      charged: false,
      quota: started.body.quota,
    })
  })

  // 실제 키가 있으면 돈이 드므로 부르지 않는다.
  const key = compose(
    ...['exec', '-T', 'insight'],
    ...['sh', '-c', 'echo "${ANTHROPIC_API_KEY:+있음}"']
  )
  if (key === '') {
    await test.step('Claude를 부를 수 없으면 503이고 횟수를 되돌린다', async () => {
      const before = await user.send('GET', '/api/v1/usage')
      const refused = await request('KEYWORD', `KR|${id}-0`)
      expect(refused.status).toBe(503)
      const after = await user.send('GET', '/api/v1/usage')
      expect(after.body).toEqual(before.body)
    })
  }
})
