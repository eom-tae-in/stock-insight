-- 관리자는 화면에서 만들 수 없다. 운영자가 DB에서 직접 정한다(ADR-0033).
alter table accounts
    add column admin boolean not null default false,
    add column suspended_at timestamptz,
    -- 마지막으로 토큰을 받은 때. 쓰는 동안 몇 분마다 바뀐다
    add column last_seen_at timestamptz;
