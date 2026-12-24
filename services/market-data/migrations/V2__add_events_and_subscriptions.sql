-- 이벤트를 유실과 중복 없이 주고받고(ADR-0005), 저장된 미국 종목만 갱신한다(ADR-0006).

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

ALTER TABLE collections
    -- 부탁받거나, 화면에서 보거나, 구독이 끊긴 마지막 날(한국 날짜). 구독 없이 90일이 지나면 지운다.
    ADD COLUMN last_used_on date NOT NULL DEFAULT current_date,
    -- 화면용 가격이 마지막으로 바뀐 판
    ADD COLUMN changed_revision bigint NOT NULL DEFAULT 1;

-- prices.updated로 알린 판. revision보다 낮으면 아직 알리지 않은 것이 있다.
ALTER TABLE market_revisions ADD COLUMN announced_revision bigint NOT NULL DEFAULT 1;

ALTER TABLE splits
    ADD COLUMN unannounced boolean NOT NULL DEFAULT true, -- 바뀐 뒤 split.detected를 확인하지 않음
    ADD COLUMN announced_state text CHECK (announced_state IN ('APPLIED', 'CANCELLED'));
CREATE INDEX splits_unannounced ON splits (id) WHERE unannounced;
