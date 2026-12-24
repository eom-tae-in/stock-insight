create table notices (
    id uuid primary key default gen_random_uuid(),
    -- INFO 안내는 닫을 수 있고 CAUTION 주의는 닫을 수 없다
    level text not null check (level in ('INFO', 'CAUTION')),
    title text not null,
    body text not null,
    banner boolean not null default false,
    published_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);
create index notices_published on notices (published_at desc);
-- 배너는 한 번에 하나만 띄운다.
create unique index notices_banner on notices (banner) where banner;

-- 배너를 닫은 사람. 다른 기기에서도 다시 뜨지 않는다.
create table notice_dismissals (
    user_id uuid not null,
    notice_id uuid not null references notices on delete cascade,
    primary key (user_id, notice_id)
);
create index notice_dismissals_notice on notice_dismissals (notice_id);
