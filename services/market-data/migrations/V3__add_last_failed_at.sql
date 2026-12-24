-- 관리자 화면의 실패 목록에 보여 줄 마지막 실패 시각.
ALTER TABLE collections ADD COLUMN last_failed_at timestamptz;
