-- 이벤트를 만든 요청의 추적 번호(ADR-0040). 받는 서비스가 같은 추적으로 잇는다.
ALTER TABLE outbox ADD COLUMN traceparent text;
