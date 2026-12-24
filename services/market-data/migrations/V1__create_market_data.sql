-- 가격을 셋으로 나눠 둔다(ADR-0007): ① raw_prices ② splits ③ prices.
-- 주와 월은 저장하지 않고 ③에서 계산한다(ADR-0027).

CREATE TABLE instruments (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    series_key text NOT NULL UNIQUE,
    calendar text NOT NULL CHECK (calendar IN ('KR', 'US')),
    kind text NOT NULL CHECK (kind IN ('STOCK', 'ETF', 'ETN', 'INDEX')),
    ticker text NOT NULL,
    name text NOT NULL,
    search_name text NOT NULL, -- 소문자, 빈칸 없음
    source_symbol text NOT NULL, -- 공급원에 물을 때 쓰는 이름
    market text,
    leveraged boolean NOT NULL DEFAULT false,
    listed boolean NOT NULL, -- 상장 폐지되면 false. 가격은 남긴다
    last_seen date, -- 공급원의 목록에서 마지막으로 본 날
    market_cap double precision,
    average_trading_value double precision,
    CHECK ((kind = 'INDEX') = (market IS NULL))
);

INSERT INTO instruments (series_key, calendar, kind, ticker, name, search_name, source_symbol, listed)
VALUES
    ('INDEX|KOSPI', 'KR', 'INDEX', 'KOSPI', '코스피', '코스피', '코스피', true),
    ('INDEX|KOSDAQ', 'KR', 'INDEX', 'KOSDAQ', '코스닥', '코스닥', '코스닥', true),
    ('INDEX|SP500', 'US', 'INDEX', 'SP500', 'S&P 500', 's&p500', '^GSPC', true),
    ('INDEX|NASDAQ', 'US', 'INDEX', 'NASDAQ', '나스닥', '나스닥', '^IXIC', true);

-- 시장이 열린 날. 행이 없는 평일은 열릴 예정이거나 아직 받지 못한 날이다.
CREATE TABLE market_days (
    calendar text NOT NULL CHECK (calendar IN ('KR', 'US')),
    date date NOT NULL,
    -- OPEN 데이터가 들어옴, CLOSED 쉰 날, EMPTY 물었지만 아직 없음
    state text NOT NULL CHECK (state IN ('OPEN', 'CLOSED', 'EMPTY')),
    checked_at timestamptz,
    PRIMARY KEY (calendar, date)
);

-- ① 그날 실제 거래된 가격. 거래가 멈춘 날은 open, high, low가 없고 close는 멈추기 전 종가다.
CREATE TABLE raw_prices (
    instrument_id integer NOT NULL REFERENCES instruments ON DELETE CASCADE,
    date date NOT NULL,
    open double precision,
    high double precision,
    low double precision,
    close double precision NOT NULL,
    volume double precision NOT NULL,
    trading_value double precision,
    change double precision, -- 국내 공급원의 "전일 대비"
    listed_shares double precision,
    PRIMARY KEY (instrument_id, date),
    CHECK ((open IS NULL) = (high IS NULL) AND (open IS NULL) = (low IS NULL))
);

-- ② 가격의 기준이 바뀐 날. from_quantity주가 to_quantity주로 바뀐 것과 같다.
CREATE TABLE splits (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    instrument_id integer NOT NULL REFERENCES instruments ON DELETE CASCADE,
    date date NOT NULL,
    -- SPLIT 분할과 병합, RIGHTS 무상증자와 유상증자 같은 권리락, UNKNOWN 이유를 정하지 못함
    kind text NOT NULL CHECK (kind IN ('SPLIT', 'RIGHTS', 'UNKNOWN')),
    from_quantity double precision NOT NULL CHECK (from_quantity > 0),
    to_quantity double precision NOT NULL CHECK (to_quantity > 0),
    source text NOT NULL CHECK (source IN ('FSC', 'YAHOO', 'ADMIN')),
    -- REVIEW는 사람이 확인할 때까지 가격에 반영하지 않는다
    state text NOT NULL CHECK (state IN ('APPLIED', 'CANCELLED', 'REVIEW')),
    decided_by_admin boolean NOT NULL DEFAULT false, -- true면 수집이 고치지 않는다
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (instrument_id, date)
);

-- ③ ①에 ②를 적용한 가격. 언제든 다시 만들 수 있다. 거래가 멈춘 날은 없다.
CREATE TABLE prices (
    instrument_id integer NOT NULL REFERENCES instruments ON DELETE CASCADE,
    date date NOT NULL,
    open double precision NOT NULL,
    high double precision NOT NULL,
    low double precision NOT NULL,
    close double precision NOT NULL,
    volume double precision NOT NULL,
    PRIMARY KEY (instrument_id, date)
);

-- ③의 판. 바뀔 때마다 는다.
CREATE TABLE market_revisions (
    market text PRIMARY KEY CHECK (market IN ('KR', 'US', 'INDEX')),
    revision bigint NOT NULL CHECK (revision >= 1)
);
INSERT INTO market_revisions VALUES ('KR', 1), ('US', 1), ('INDEX', 1);

-- 종목마다 따로 받는 미국 시계열의 수집 상태
CREATE TABLE collections (
    instrument_id integer PRIMARY KEY REFERENCES instruments ON DELETE CASCADE,
    state text NOT NULL CHECK (state IN ('QUEUED', 'COLLECTING', 'READY', 'FAILED')),
    attempts integer NOT NULL DEFAULT 0, -- 이어서 실패한 횟수
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_success_at timestamptz,
    last_full_at timestamptz, -- 5년치를 통째로 받은 때
    last_error text
);
INSERT INTO collections (instrument_id, state)
SELECT id, 'QUEUED' FROM instruments WHERE kind = 'INDEX' AND calendar = 'US';

-- 공급원이 막은 동안 쉬는 시간
CREATE TABLE provider_blocks (
    provider text PRIMARY KEY,
    failures integer NOT NULL,
    blocked_until timestamptz NOT NULL
);

-- 미리 아는 휴장일. 여기에 없는 휴장일은 다음 거래일 데이터가 들어올 때 CLOSED로 적는다.
INSERT INTO market_days (calendar, date, state)
SELECT 'KR', date::date, 'CLOSED'
FROM unnest(ARRAY[
    '2026-12-25', '2026-12-31',
    '2027-01-01', '2027-02-08', '2027-02-09', '2027-03-01', '2027-05-03', '2027-05-05', '2027-05-13',
    '2027-07-19', '2027-08-16', '2027-09-14', '2027-09-15', '2027-09-16', '2027-10-04', '2027-10-11',
    '2027-12-27', '2027-12-31'
]) AS date
UNION ALL
SELECT 'US', date::date, 'CLOSED'
FROM unnest(ARRAY[
    '2026-12-25',
    '2027-01-01', '2027-01-18', '2027-02-15', '2027-03-26', '2027-05-31', '2027-06-18', '2027-07-05',
    '2027-09-06', '2027-11-25', '2027-12-24',
    '2028-01-17', '2028-02-21', '2028-04-14', '2028-05-29', '2028-06-19', '2028-07-04', '2028-09-04',
    '2028-11-23', '2028-12-25'
]) AS date;
