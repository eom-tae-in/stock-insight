import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { compose, sql, User } from './support'

// 찾기 요청이 analysis를 거쳐 insight에서 실제로 계산되는지 본다. 화면은 5-A에서 만들므로 api-gateway를 바로 부른다.
// 공급원을 켜지 않으므로 지어낸 주가와 관심도를 DB에 넣는다. 로컬과 자동 검사에서만 쓴다.

const DAYS = 500

/** 날마다 바뀌는 지어낸 값. 최근 열흘의 난수를 더한 것이라 한 주의 변화가 다음 주와 이어지지 않는다. */
const level = (seed: string, date: string) =>
  `(select sum(hashtext(${seed} || (${date} - back)::text) / 4294967296.0) from generate_series(0, 9) back)`

/** 국내 종목 30개를 넣는다. 0번의 주가만 관심도를 따라 움직인다. */
function addMarket(id: string) {
  sql(
    'market_data',
    `begin;
     insert into market_days (calendar, date, state, checked_at)
       select 'KR', day::date, 'OPEN', now()
       from generate_series(current_date - ${DAYS}, current_date - 1, interval '1 day') day
       where extract(isodow from day) < 6
       on conflict do nothing;
     insert into prices (instrument_id, date, open, high, low, close, volume)
       select i.id, d.date, 1000, 1000, 1000, 1000, 0
       from instruments i, market_days d
       where i.series_key in ('INDEX|KOSPI', 'INDEX|KOSDAQ') and d.calendar = 'KR' and d.state = 'OPEN'
       on conflict do nothing;
     insert into raw_prices (instrument_id, date, open, high, low, close, volume)
       select p.* from prices p join instruments i on i.id = p.instrument_id
       where i.series_key in ('INDEX|KOSPI', 'INDEX|KOSDAQ')
       on conflict do nothing;
     insert into instruments (series_key, calendar, kind, ticker, name, search_name, source_symbol,
                              market, listed, market_cap, average_trading_value)
       select 'KR|' || code, 'KR', 'STOCK', code, '예시 ' || code, '예시' || code, code, 'KOSPI', true, 1e12, 5e9
       from (select '${id}-' || n as code from generate_series(0, 29) n) codes;
     insert into prices (instrument_id, date, open, high, low, close, volume)
       select id, date, price, price, price, price, 1000
       from (
         select i.id, d.date, 1000 * exp(0.1 * ${level(
           `case i.ticker when '${id}-0' then '${id}' else i.ticker end`,
           'd.date'
         )}) as price
         from instruments i, market_days d
         where i.ticker like '${id}-%' and d.calendar = 'KR' and d.state = 'OPEN'
           and d.date >= current_date - ${DAYS}
       ) made;
     insert into market_revisions (market, revision) values ('KR', 1)
       on conflict (market) do update set revision = market_revisions.revision + 1;
     commit;`
  )
}

function addInterest(id: string, key: string) {
  sql(
    'trend_data',
    `with added as (
       insert into series (series_key, provider, state, pool, next_attempt_at, last_used_on, revision, data_through)
       values ('${key}', 'NAVER', 'READY', 'USER', now() + interval '1 day', current_date, 1, current_date - 1)
       returning id
     )
     insert into revisions (series_id, revision, starts_on, step_days, "values", fetched_at)
       select id, 1, current_date - ${DAYS}, 1, (
         select array_agg(50 + 8 * ${level(`'${id}'`, 'day::date')} order by day)
         from generate_series(current_date - ${DAYS}, current_date - 1, interval '1 day') day
       ), now()
       from added`
  )
}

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
