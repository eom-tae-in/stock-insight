-- 탈퇴한 사람의 데이터를 analysis에서 지울 일. 다 지우면 줄도 지운다(ADR-0033).
create table withdrawals (
    user_id uuid primary key,
    requested_at timestamptz not null default now(),
    next_attempt_at timestamptz not null default now()
);
create index withdrawals_next on withdrawals (next_attempt_at);
