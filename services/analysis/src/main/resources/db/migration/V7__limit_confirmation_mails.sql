-- 확인 메일은 아무 주소나 적어 보낼 수 있다. 남에게 여러 번 보내거나 하루 한도를 다 쓰지 못하게 따로 센다(ADR-0036).
alter table mail_counts add column confirmations integer not null default 0 check (confirmations >= 0);

-- 한 주소로 하루에 보낸 확인 메일 수. 탈퇴하고 다시 가입해도 이어지도록 사용자 번호 없이 센다.
-- 주소는 적지 않고 해시만 남기며, 날이 바뀌면 지운다.
create table confirmation_mail_counts (
    address_hash bytea not null,
    day date not null,
    sent integer not null check (sent >= 0),
    primary key (address_hash, day)
);
