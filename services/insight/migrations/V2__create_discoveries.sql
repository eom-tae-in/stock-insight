-- 관계 높은 키워드와 종목 찾기. 결정은 ADR-0014, ADR-0031에 있다.

-- 누가 시작했는지는 남기지 않는다. 끝나고 30일 뒤 지운다.
CREATE TABLE discoveries (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    base_series_key text NOT NULL,
    target text NOT NULL CHECK (target IN ('KEYWORD', 'KR_STOCK', 'US_STOCK')),
    state text NOT NULL DEFAULT 'RUNNING' CHECK (state IN ('RUNNING', 'WAITING_QUOTA', 'SUCCEEDED', 'FAILED')),
    stage text NOT NULL CHECK (stage IN ('SELECTING', 'COLLECTING', 'CALCULATING', 'DONE')),
    stage_since timestamptz NOT NULL, -- 이 단계를 시작했거나 한도 대기에서 풀린 때
    requested boolean NOT NULL DEFAULT false, -- 이 단계에 필요한 수집을 부탁했다
    done integer NOT NULL DEFAULT 0,
    total integer NOT NULL DEFAULT 0,
    candidate_count integer NOT NULL DEFAULT 0,
    passed_count integer, -- 끝나기 전에는 null
    finished_at timestamptz,
    -- 끝난 뒤 관심도가 갱신될 때마다 wanted가 는다. calculated가 더 작으면 다시 계산한다.
    wanted bigint NOT NULL DEFAULT 1,
    calculated bigint NOT NULL DEFAULT 0,
    attempts integer NOT NULL DEFAULT 0, -- 이어서 실패한 횟수
    next_attempt_at timestamptz NOT NULL,
    CHECK ((state IN ('SUCCEEDED', 'FAILED')) = (finished_at IS NOT NULL)),
    CHECK ((state = 'SUCCEEDED') = (passed_count IS NOT NULL) AND (state = 'SUCCEEDED') = (stage = 'DONE'))
);
-- 대상마다 하나다. 실패한 것은 새로 시작할 수 있다.
CREATE UNIQUE INDEX discoveries_one ON discoveries (base_series_key, target) WHERE state <> 'FAILED';
CREATE INDEX discoveries_waiting ON discoveries (next_attempt_at)
    WHERE state IN ('RUNNING', 'WAITING_QUOTA') OR state = 'SUCCEEDED' AND wanted > calculated;

-- 찾기의 후보와 결과. 국내 종목 찾기는 전 종목이 후보라 통과한 것만 적는다.
CREATE TABLE candidates (
    discovery_id uuid NOT NULL REFERENCES discoveries ON DELETE CASCADE,
    series_key text NOT NULL,
    name text NOT NULL,
    -- 종목일 때만 있다.
    ticker text,
    market text,
    product_type text,
    leveraged boolean,
    market_cap double precision,
    average_trading_value double precision,
    -- 계산하기 전에는 모두 null이다.
    verdict text CHECK (verdict IN ('CLEAR', 'MODERATE', 'NONE', 'INSUFFICIENT_DATA')),
    direction text CHECK (direction IN ('SAME', 'OPPOSITE')),
    lag_weeks smallint CHECK (lag_weeks BETWEEN -4 AND 4),
    correlation double precision,
    chance double precision, -- 후보 수까지 반영한 우연일 확률
    period_from date,
    period_to date,
    calculated_at timestamptz,
    PRIMARY KEY (discovery_id, series_key)
);
CREATE INDEX candidates_series ON candidates (series_key);

-- Claude가 고른 후보. 30일 동안 같은 것을 다시 묻지 않는다.
CREATE TABLE selections (
    target text NOT NULL,
    subject text NOT NULL, -- 물어본 종목명이나 키워드
    names text[] NOT NULL,
    selected_at timestamptz NOT NULL,
    PRIMARY KEY (target, subject)
);

-- Claude에 쓴 돈. 부르기 전에 가장 많이 들 값을 적고, 답을 받으면 실제 값으로 고친다.
CREATE TABLE llm_spending (
    month date PRIMARY KEY, -- UTC 달의 첫날
    nano_dollars bigint NOT NULL
);
