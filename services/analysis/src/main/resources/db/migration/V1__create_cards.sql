-- 보관함의 카드 한 장(ADR-0012). 상대가 없는 단독 카드는 한쪽 키가 비어 있다.
CREATE TABLE cards (
    id uuid PRIMARY KEY, -- 구독 번호로도 쓴다. 지운 뒤에 다시 쓰지 않는다
    user_id uuid NOT NULL,
    collection text NOT NULL CHECK (collection IN ('KEYWORDS', 'STOCKS')),
    interest_key text,
    keyword_label text, -- 사용자가 입력한 표기
    stock_key text,
    stock_name text,
    stock_ticker text,
    stock_market text,
    version bigint NOT NULL CHECK (version >= 1), -- 카드가 바뀔 때마다 는다
    created_at timestamptz NOT NULL,
    CHECK ((interest_key IS NULL) = (keyword_label IS NULL)),
    CHECK (num_nulls(stock_key, stock_name, stock_ticker, stock_market) IN (0, 4)),
    CHECK (CASE collection WHEN 'KEYWORDS' THEN interest_key IS NOT NULL ELSE stock_key IS NOT NULL END),
    CONSTRAINT cards_same UNIQUE NULLS NOT DISTINCT (user_id, collection, interest_key, stock_key)
);
CREATE INDEX cards_newest ON cards (user_id, collection, created_at DESC, id DESC);
-- 수집 서비스가 하루 한 번 구독을 비교할 때 쓴다
CREATE INDEX cards_interest ON cards (interest_key) WHERE interest_key IS NOT NULL;
CREATE INDEX cards_stock ON cards (stock_key) WHERE stock_key IS NOT NULL;
