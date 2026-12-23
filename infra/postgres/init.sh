#!/bin/sh
# 서비스마다 자기 DB와 계정을 만들고, 자기 DB에만 접속하게 한다.
# 로컬, E2E, 운영이 이 파일을 같이 쓴다(ADR-0024). 빈 데이터 폴더로 처음 켤 때 한 번 실행된다.
set -eu

create() {
  psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres -v name="$1" -v password="$2" <<'SQL'
CREATE ROLE :"name" LOGIN PASSWORD :'password';
CREATE DATABASE :"name" OWNER :"name";
REVOKE ALL ON DATABASE :"name" FROM PUBLIC;
SQL
}

create auth "$AUTH_DB_PASSWORD"
create analysis "$ANALYSIS_DB_PASSWORD"
create market_data "$MARKET_DATA_DB_PASSWORD"
create trend_data "$TREND_DATA_DB_PASSWORD"
create insight "$INSIGHT_DB_PASSWORD"

psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d postgres <<'SQL'
REVOKE ALL ON DATABASE postgres, template1 FROM PUBLIC;
SQL
