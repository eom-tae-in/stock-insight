-- 관리자 화면의 실패 목록에 보여 줄 마지막 실패 시각.
ALTER TABLE series ADD COLUMN last_failed_at timestamptz;
