-- 카드에 쓰는 한 쌍의 관계 판정과 처리한 이벤트. 결정은 ADR-0011, ADR-0030에 있다.

-- 누가 보는지는 모르고 쌍만 안다. 90일 동안 아무도 묻지 않으면 지운다.
CREATE TABLE relations (
    interest_series_key text NOT NULL,
    stock_series_key text NOT NULL,
    last_used_on date NOT NULL, -- 마지막으로 물어본 날(한국 날짜)
    -- 데이터가 바뀔 때마다 wanted가 는다. calculated가 더 작으면 다시 계산한다.
    wanted bigint NOT NULL DEFAULT 1,
    calculated bigint NOT NULL DEFAULT 0,
    attempts integer NOT NULL DEFAULT 0, -- 이어서 실패한 횟수
    next_attempt_at timestamptz NOT NULL,
    -- 마지막 결과. 계산한 적이 없으면 모두 null이다.
    benchmark_key text, -- 시장 영향을 뺀 지수
    verdict text CHECK (verdict IN ('CLEAR', 'MODERATE', 'NONE', 'INSUFFICIENT_DATA')),
    direction text CHECK (direction IN ('SAME', 'OPPOSITE')),
    lag_weeks smallint CHECK (lag_weeks BETWEEN -4 AND 4),
    correlation double precision,
    period_from date,
    period_to date,
    calculated_at timestamptz,
    PRIMARY KEY (interest_series_key, stock_series_key),
    CHECK ((verdict IS NULL) = (calculated_at IS NULL) AND (verdict IS NULL) = (period_from IS NULL)
        AND (verdict IS NULL) = (period_to IS NULL))
);
CREATE INDEX relations_waiting ON relations (next_attempt_at) WHERE wanted > calculated;
CREATE INDEX relations_stock ON relations (stock_series_key text_pattern_ops);

-- 처리한 이벤트. 30일 뒤 지운다.
CREATE TABLE inbox (
    event_id uuid PRIMARY KEY,
    received_at timestamptz NOT NULL
);
