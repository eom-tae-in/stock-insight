#!/bin/sh
# 전체 백업을 하나 만들고 7일이 지난 것을 지운다. 매일 실행한다.
set -eu

pgbackrest --stanza=main stanza-create # 이미 있으면 확인만 한다
pgbackrest --stanza=main --type=full backup
pgbackrest --stanza=main info
