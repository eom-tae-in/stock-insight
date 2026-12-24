-- 주간 요약 메일(ADR-0015, ADR-0033). 끄면 주소까지 지우므로, 줄이 없으면 꺼진 것이다.
create table weekly_mails (
    user_id uuid primary key,
    address text not null,
    -- 이 주소로 보낸 메일에만 있는 값. 확인과 그만 받기에 쓴다.
    token text not null unique,
    asked_at timestamptz not null,
    -- 비어 있으면 확인 메일의 버튼을 아직 누르지 않았다. 요약을 보내지 않는다.
    confirmed_at timestamptz,
    -- 마지막으로 처리한 주의 월요일. 보내기 전에 적어 같은 주를 두 번 보내지 않는다.
    last_week date
);

-- 하루에 보낸 메일 수. 메일 업체의 한도를 넘지 않게 한다. 날짜는 한국 날짜다.
create table mail_counts (
    day date primary key,
    sent integer not null check (sent >= 0)
);
