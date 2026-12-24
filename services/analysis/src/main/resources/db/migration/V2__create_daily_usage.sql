-- 사용자가 하루에 쓴 횟수(ADR-0010). 날짜는 한국 날짜다.
CREATE TABLE daily_usage (
    user_id uuid NOT NULL,
    used_on date NOT NULL,
    kind text NOT NULL,
    used integer NOT NULL CHECK (used >= 0),
    PRIMARY KEY (user_id, used_on, kind)
);
CREATE INDEX daily_usage_old ON daily_usage (used_on);
