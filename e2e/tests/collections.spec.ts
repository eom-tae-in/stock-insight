import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { compose, sql, User } from './support'

// 카드를 저장하고 지운 것이 수집 서비스까지 빠짐없이 가는지 본다. 화면은 5-A에서 만들므로 api-gateway를 바로 부른다.
// RabbitMQ를 멈추고 DB를 들여다보므로 로컬과 자동 검사에서만 쓴다.

/** 수집 서비스가 아는 구독. "키 활성 버전" */
function subscriptions(database: string, cardId: string) {
  return sql(
    database,
    `select concat_ws(' ', series_key, active, version) from subscriptions
     where subscription_id = '${cardId}'`
  )
}

const waiting = () =>
  sql('analysis', 'select count(*) from outbox where published_at is null')

function unprocessed() {
  const queues = compose(
    ...['exec', '-T', 'rabbitmq', 'rabbitmqctl', '-q'],
    ...['list_queues', 'name', 'messages']
  )
  return ['market-data', 'trend-data'].map(
    name =>
      queues
        .split('\n')
        .map(line => line.trim().split(/\s+/))
        .find(([queue]) => queue === name)?.[1]
  )
}

test('저장하고 지운 것이 RabbitMQ가 멈춰도 수집 서비스에 간다', async ({
  page,
  browser,
}) => {
  test.setTimeout(240_000)
  const slow = { timeout: 60_000 }
  const user = await User.signUp(page)
  const id = randomUUID().slice(0, 8)

  // 공급원을 켜지 않아 종목 목록이 비어 있으므로 예시 종목을 하나 넣는다.
  const stock = `US|E2E-${id}`
  sql(
    'market_data',
    `insert into instruments (series_key, calendar, kind, ticker, name, search_name, source_symbol, market, listed)
     values ('${stock}', 'US', 'STOCK', 'E2E-${id}', '예시 ${id}', '예시${id}', 'E2E-${id}', 'NYSE_ARCA', true)`
  )
  const resolve = async (keyword: string) => {
    const query = new URLSearchParams({ provider: 'NAVER', keyword })
    const { body } = await user.send('GET', `/api/v1/interest-keys?${query}`)
    return body.series_key as string
  }
  const first = await resolve(`첫째 ${id}`)
  const second = await resolve(`둘째 ${id}`)

  await test.step('새 시계열만 횟수를 쓴다', async () => {
    for (const charged of [true, false]) {
      const collected = await user.send('POST', '/api/v1/collection-requests', {
        series_key: first,
        purpose: 'SAVE',
      })
      expect(collected.status).toBe(202)
      expect(collected.body.charged).toBe(charged)
      expect(collected.body.quota.remaining).toBe(9)
    }
  })

  const save = async (card: object) => {
    const saved = await user.send('POST', '/api/v1/cards', card)
    expect(saved.status).toBe(201)
    return saved.body
  }
  const pair = await save({
    collection: 'KEYWORDS',
    interest_series_key: first,
    keyword_label: '첫째',
    stock_series_key: stock,
  })
  expect(pair.stock).toMatchObject({ ticker: `E2E-${id}`, market: 'NYSE_ARCA' })
  const inTrend = (cardId: string) => subscriptions('trend_data', cardId)
  const inMarket = (cardId: string) => subscriptions('market_data', cardId)
  await expect.poll(() => inTrend(pair.card_id), slow).toBe(`${first} t 1`)
  await expect.poll(() => inMarket(pair.card_id), slow).toBe(`${stock} t 1`)

  await test.step('다른 사용자에게는 없는 카드다', async () => {
    const context = await browser.newContext()
    const stranger = await User.signUp(await context.newPage())
    const path = `/api/v1/cards/${pair.card_id}`
    expect((await stranger.send('GET', path)).status).toBe(404)
    expect((await stranger.send('DELETE', path)).status).toBe(404)
    const list = await stranger.send('GET', '/api/v1/cards?collection=KEYWORDS')
    expect(list.body.items).toEqual([])
    await context.close()
  })

  let single: { card_id: string }
  await test.step('RabbitMQ가 멈춘 동안 저장하고 지운다', async () => {
    compose('stop', 'rabbitmq')
    try {
      single = await save({
        collection: 'KEYWORDS',
        interest_series_key: second,
        keyword_label: '둘째',
      })
      const path = `/api/v1/cards/${pair.card_id}`
      expect((await user.send('DELETE', path)).status).toBe(204)
      expect(Number(waiting())).toBeGreaterThanOrEqual(3)
    } finally {
      compose('start', 'rabbitmq')
    }
    await expect.poll(() => inTrend(single.card_id), slow).toBe(`${second} t 1`)
    await expect.poll(() => inTrend(pair.card_id), slow).toBe(`${first} f 2`)
    await expect.poll(() => inMarket(pair.card_id), slow).toBe(`${stock} f 2`)
  })

  await test.step('같은 이벤트가 다시, 늦게 와도 그대로다', async () => {
    const mine = `data->>'subscription_id' in ('${pair.card_id}', '${single.card_id}')`
    // 처음에는 같은 번호로, 다음에는 새 번호로 보낸다. 새 번호면 지운 뒤에 옛 저장 이벤트가 늦게 온 것과 같다.
    for (const number of ['event_id', 'gen_random_uuid()']) {
      sql(
        'analysis',
        `update outbox set published_at = null, event_id = ${number} where ${mine}`
      )
      await expect.poll(waiting, slow).toBe('0')
      await expect.poll(unprocessed, slow).toEqual(['0', '0'])
      expect(inTrend(single.card_id)).toBe(`${second} t 1`)
      expect(inTrend(pair.card_id)).toBe(`${first} f 2`)
      expect(inMarket(pair.card_id)).toBe(`${stock} f 2`)
    }
  })

  await test.step('잃어버린 구독은 비교해서 되살린다', async () => {
    sql(
      'trend_data',
      `delete from subscriptions where subscription_id = '${single.card_id}'`
    )
    compose('restart', 'trend-data') // 켤 때 한 번 비교한다
    await expect.poll(() => inTrend(single.card_id), slow).toBe(`${second} t 1`)
  })
})
