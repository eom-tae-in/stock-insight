#!/bin/sh
# 지어낸 데이터를 운영에 가까운 양으로 넣는다. 새로 띄운 k3d에만 쓴다. 먼저 users.mjs로 사용자를 만든다.
#   국내 4,000종목과 미국 11,000종목(가격은 300개), 6.3년 치 일별 가격, 네이버 키워드 1,500개의 5년 치 관심도
#   지어낸 사용자 2,000명과 users.mjs로 만든 사용자의 카드 20장씩
set -eu
kube="kubectl --context k3d-stock-insight -n stock-insight"
sql() { $kube exec -i statefulset/postgres -c postgres -- psql -U postgres -d "$1" -v ON_ERROR_STOP=1 -q; }

echo 가격
sql market_data <<'SQL' &
begin;
set local session_replication_role = replica; -- 참조를 한 줄씩 확인하지 않는다
insert into market_days (calendar, date, state, checked_at)
  select calendar, day::date, 'OPEN', now()
  from generate_series(current_date - 2300, current_date - 1, interval '1 day') day,
       (values ('KR'), ('US')) calendars (calendar)
  where extract(isodow from day) < 6
  on conflict do nothing;
insert into instruments (series_key, calendar, kind, ticker, name, search_name, source_symbol,
                         market, listed, market_cap, average_trading_value)
  select calendar || '|' || code, calendar, case when n % 3 = 0 then 'ETF' else 'STOCK' end, code,
         '부하시험 ' || md5(code), '부하시험' || md5(code), code, market, true, 1e13 / (n + 1), 5e9
  from (select 'KR' as calendar, 'L' || lpad(n::text, 5, '0') as code, n, case when n % 2 = 0 then 'KOSPI' else 'KOSDAQ' end as market
        from generate_series(0, 3999) n
        union all
        select 'US', 'LU' || n, n, case when n % 2 = 0 then 'NYSE' else 'NASDAQ' end from generate_series(0, 10999) n) made;
insert into collections (instrument_id, state, last_success_at, next_attempt_at)
  select id, 'READY', now(), now() + interval '7 days' from instruments
  where calendar = 'US' and (kind = 'INDEX' or ticker in (select 'LU' || n from generate_series(0, 299) n))
  on conflict (instrument_id) do update set state = 'READY', last_success_at = now(), next_attempt_at = now() + interval '7 days';
insert into prices (instrument_id, date, open, high, low, close, volume)
  select id, date, price, price * 1.01, price * 0.99, price * 1.005, 100000
  from (select i.id, d.date, round((30000 * exp(sum(0.02 * (random() * 2 - 1)) over (partition by i.id order by d.date)))::numeric, 2)::double precision as price
        from instruments i join market_days d on d.calendar = i.calendar and d.state = 'OPEN'
        where i.calendar = 'KR' or i.kind = 'INDEX' or i.id in (select instrument_id from collections)) made;
insert into raw_prices (instrument_id, date, open, high, low, close, volume) select * from prices;
update market_revisions set revision = revision + 1, announced_revision = revision + 1;
commit;
vacuum analyze;
SQL
echo 관심도
sql trend_data <<'SQL' &
begin;
insert into published_days values ('NAVER', current_date - 1830, current_date - 1, '{}', now()) on conflict do nothing;
with added as (
  insert into series (series_key, provider, state, pool, next_attempt_at, last_used_on, revision, data_through)
    select 'naver|부하시험' || n || '|device=all|gender=all|age=all', 'NAVER', 'READY', 'USER',
           now() + interval '7 days', current_date, 1, current_date - 1
    from generate_series(0, 1499) n returning id)
insert into revisions (series_id, revision, starts_on, step_days, "values", fetched_at)
  select id, 1, current_date - 1826, 1,
         (select array_agg(round((50 + 40 * sin(day / 60.0 + id) + 8 * random())::numeric, 5)::double precision order by day)
          from generate_series(1, 1826) day), now()
  from added;
commit;
vacuum analyze;
SQL
wait

echo 카드
users=$(echo "select id from accounts where provider_user_id like 'load-%'" | $kube exec -i statefulset/postgres -c postgres -- psql -U postgres -d auth -qAt | sed "s/.*/('&')/" | paste -sd, -)
sql analysis <<SQL
begin;
create temp table people as
  select id::uuid from (values $users) made (id)
  union all select gen_random_uuid() from generate_series(1, 2000);
-- 인기 있는 키워드에 몰리게 고르고, 키워드 하나에는 종목 5개 가운데 하나를 붙인다.
insert into cards (id, user_id, collection, interest_key, keyword_label, stock_key, stock_name, stock_ticker, stock_market, version, created_at)
  select gen_random_uuid(), id, collection, 'naver|부하시험' || k || '|device=all|gender=all|age=all', '부하시험' || k,
         'KR|' || code, '부하시험 ' || code, code, 'KOSPI', 1, now() - random() * interval '60 days'
  from (select id, collection, k, 'L' || lpad(((k * 7 + s) % 4000)::text, 5, '0') as code
        from (select id, collection, floor(1500 * random() ^ 2)::int as k, floor(5 * random())::int as s
              from people, (values ('KEYWORDS'), ('STOCKS')) c (collection), generate_series(1, 10)) picked) made
  on conflict do nothing;
commit;
vacuum analyze;
SQL
echo 끝
