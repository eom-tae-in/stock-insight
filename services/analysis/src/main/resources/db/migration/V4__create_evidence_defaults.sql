-- 근거 보기의 "이 설정을 기본으로". 끄면 줄을 지운다.
CREATE TABLE evidence_defaults (
    user_id uuid PRIMARY KEY,
    analysis_months integer CHECK (analysis_months IN (6, 12, 24, 60)), -- 비어 있으면 카드의 판정과 같은 기간
    return_basis text NOT NULL CHECK (return_basis IN ('EXCESS', 'ABSOLUTE'))
);
