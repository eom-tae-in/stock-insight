import { sql } from './support'

// 공급원을 켜지 않으므로 지어낸 주가와 관심도를 DB에 넣는다. 로컬과 자동 검사에서만 쓴다.

const DAYS = 500

/** 날마다 바뀌는 지어낸 값. 최근 열흘의 난수를 더한 것이라 한 주의 변화가 다음 주와 이어지지 않는다. */
const level = (seed: string, date: string) =>
  `(select sum(hashtext(${seed} || (${date} - back)::text) / 4294967296.0) from generate_series(0, 9) back)`

/** 국내 종목 30개를 넣는다. 0번의 주가만 `addInterest(id, …)`의 관심도를 따라 움직인다. 이름은 `예시 {id}-0`이다. */
export function addMarket(id: string) {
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
     insert into raw_prices (instrument_id, date, open, high, low, close, volume)
       select p.* from prices p join instruments i on i.id = p.instrument_id
       where i.ticker like '${id}-%';
     insert into market_revisions (market, revision) values ('KR', 1)
       on conflict (market) do update set revision = market_revisions.revision + 1;
     commit;`
  )
}

export function addInterest(id: string, key: string) {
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
