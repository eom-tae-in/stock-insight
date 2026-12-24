-- 계정은 "공급자 + 공급자의 사용자 번호"로만 구분한다. 이메일은 같아도 되고 없어도 된다(ADR-0003).
create table accounts (
    id uuid primary key default uuidv7(),
    provider text not null check (provider in ('google', 'kakao', 'naver')),
    provider_user_id text not null,
    email text,
    terms_version text not null,
    terms_agreed_at timestamptz not null default now(),
    created_at timestamptz not null default now(),
    unique (provider, provider_user_id)
);
