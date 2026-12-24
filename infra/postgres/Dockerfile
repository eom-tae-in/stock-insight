# PostgreSQL에 백업 도구만 더한 이미지. 로컬, 자동 검사, 운영이 함께 쓴다(ADR-0037).
FROM postgres:18.7-alpine

# 2.59.3보다 낮은 버전은 백업을 잠그는 열쇠가 약하다.
RUN apk add --no-cache 'pgbackrest>=2.59.3'

COPY pgbackrest.conf /etc/pgbackrest/pgbackrest.conf
COPY restore.sh backup.sh verify.sh /usr/local/bin/
