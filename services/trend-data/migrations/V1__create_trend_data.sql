-- 관심도 시계열과 공급자 한도. 결정은 ADR-0008, ADR-0010, ADR-0028에 있다.

-- 시계열마다 한 줄. 데이터를 지워도 판 번호를 이어 가려고 줄은 남긴다.
CREATE TABLE series (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    series_key text NOT NULL UNIQUE,
    provider text NOT NULL CHECK (provider IN ('NAVER', 'GOOGLE')),
    state text NOT NULL CHECK (state IN ('NOT_COLLECTED', 'QUEUED', 'COLLECTING', 'READY', 'FAILED', 'WAITING_QUOTA')),
    -- 처음 받을 때 쓸 예산
    pool text NOT NULL CHECK (pool IN ('USER', 'DISCOVERY')),
    attempts integer NOT NULL DEFAULT 0, -- 이어서 실패한 횟수
    next_attempt_at timestamptz NOT NULL,
    last_error text,
    -- 부탁받거나, 화면에서 보거나, 구독이 바뀐 마지막 날(한국 날짜). 구독 없이 90일이 지나면 데이터를 지운다.
    last_used_on date NOT NULL,
    revision bigint NOT NULL DEFAULT 0, -- 지금 보여 주는 판. 0이면 받은 적이 없다
    data_through date -- 지금 판의 마지막 날. 데이터가 없으면 null
);
CREATE INDEX series_waiting ON series (provider, state, next_attempt_at);

-- 갱신 한 번이 한 줄이다. 지금 판과 바로 앞의 판만 남긴다.
CREATE TABLE revisions (
    series_id integer NOT NULL REFERENCES series ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision >= 1),
    starts_on date NOT NULL,
    step_days integer NOT NULL CHECK (step_days IN (1, 7)), -- 값 하나가 나타내는 날수
    "values" double precision[] NOT NULL, -- null은 공급원이 빠뜨린 칸
    fetched_at timestamptz NOT NULL,
    PRIMARY KEY (series_id, revision)
);

-- 공급원에 보낸 요청 수. 보내기 전에 적는다.
CREATE TABLE provider_usage (
    provider text NOT NULL,
    period_ends_on date NOT NULL, -- 한도가 다시 채워지는 날
    pool text NOT NULL CHECK (pool IN ('USER', 'DISCOVERY', 'REFRESH', 'CHECK')),
    used integer NOT NULL CHECK (used >= 0),
    PRIMARY KEY (provider, period_ends_on, pool)
);

-- 공급원이 알려 준 한도 기간과 남은 건수. SerpApi만 있다.
CREATE TABLE provider_accounts (
    provider text PRIMARY KEY,
    period_ends_on date NOT NULL,
    remaining integer NOT NULL,
    checked_at timestamptz NOT NULL
);

-- 네이버가 값을 낸 날. 늘 검색되는 기준 검색어로 확인한다.
CREATE TABLE published_days (
    provider text PRIMARY KEY,
    first_day date NOT NULL,
    last_day date NOT NULL,
    holes date[] NOT NULL, -- 그 사이에서 공급원이 빠뜨린 날
    checked_at timestamptz NOT NULL
);

-- 이어서 실패한 횟수와 쉬는 시간. 성공하면 지운다.
CREATE TABLE provider_blocks (
    provider text PRIMARY KEY,
    failures integer NOT NULL,
    blocked_until timestamptz NOT NULL
);

-- 보낼 이벤트. 업무 데이터와 같은 트랜잭션에 적고, 보낸 뒤 7일이 지나면 지운다.
CREATE TABLE outbox (
    seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id uuid NOT NULL DEFAULT gen_random_uuid(),
    type text NOT NULL,
    data jsonb NOT NULL,
    occurred_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
CREATE INDEX outbox_waiting ON outbox (seq) WHERE published_at IS NULL;

-- 처리한 이벤트. 30일 뒤 지운다.
CREATE TABLE inbox (
    event_id uuid PRIMARY KEY,
    received_at timestamptz NOT NULL
);

-- 누가 저장했는지는 모르고 카드 번호만 안다. 비활성은 늦게 온 이벤트를 거르려고 30일 남긴다.
CREATE TABLE subscriptions (
    subscription_id uuid NOT NULL,
    series_key text NOT NULL,
    active boolean NOT NULL,
    version bigint NOT NULL CHECK (version >= 1),
    changed_at timestamptz NOT NULL,
    PRIMARY KEY (subscription_id, series_key)
);
CREATE INDEX subscriptions_active ON subscriptions (series_key) WHERE active;
