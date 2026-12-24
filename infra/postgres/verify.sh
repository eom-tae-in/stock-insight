#!/bin/sh
# 가장 최근 백업을 빈 DB에 실제로 복구하고 모든 데이터를 읽어 본다. 운영 DB는 건드리지 않는다.
#   verify.sh       일요일에만 한다
#   verify.sh now   바로 한다
set -eu

if [ "${1:-}" != now ] && [ "$(TZ=Asia/Seoul date +%u)" != 7 ]; then
  echo "일요일에만 복구를 확인한다"
  exit
fi

export PGDATA=/verify/data PGHOST=/verify PGUSER=postgres
rm -rf "$PGDATA"
mkdir -m 0700 "$PGDATA"
# archive-mode=off: 복구한 DB가 자기 변경 기록을 운영 백업에 올리지 않게 한다.
pgbackrest --stanza=main "--pg1-path=$PGDATA" --archive-mode=off restore
pg_ctl start --silent --wait --timeout 3600 \
  --options "-c listen_addresses='' -c unix_socket_directories=/verify -c shared_buffers=64MB"
trap 'pg_ctl stop --silent --mode fast' EXIT
until [ "$(psql -d postgres -Atc 'select pg_is_in_recovery()')" = f ]; do sleep 1; done

for database in auth analysis market_data trend_data insight; do
  tables=$(psql -d "$database" -v ON_ERROR_STOP=1 -Atc 'select count(*) from flyway_schema_history where success')
  [ "$tables" -gt 0 ]
  # 모든 행을 읽어 깨진 곳이 없는지 본다.
  pg_dump --file /dev/null "$database"
  echo "$database 복구됨. DB 변경 파일 $tables개, $(psql -d "$database" -Atc 'select pg_size_pretty(pg_database_size(current_database()))')"
done
echo "복구 확인 끝"
