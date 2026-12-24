# ADR-0034. 배포 설정은 로컬 k3d와 운영이 함께 쓰고, DB 변경 파일은 이미지에 넣는다

- 상태: 확정. 이 문서의 세부는 구현하면서 정했다(위임, 사용자 확인 전)
- 결정: 2026-12-24
- 관련: [ADR-0016](./0016-database-access-and-migrations.md), [ADR-0017](./0017-hosting.md), [ADR-0018](./0018-gitops-and-secrets.md), [ADR-0025](./0025-monorepo-ci-cd.md)

## 배경

k3s, Argo CD, Kustomize를 쓰기로 했지만([ADR-0018](./0018-gitops-and-secrets.md)) 서비스마다 무엇을 어떻게 띄울지와 무료 서버에 다 들어가는지는 정하지 않았다. 5-C를 만들며 정한 것을 이 문서에 모은다.

## 결정

**무엇을 어떻게 띄우나**

- PostgreSQL, RabbitMQ, Redis도 Helm이 아니라 Kustomize로 적고, 로컬과 같은 공식 이미지를 한 대씩 띄운다. **ADR-0018의 "RabbitMQ는 Helm"을 바꾼 것이다.** Sealed Secrets와 Argo CD처럼 만든 곳이 설치 파일을 주는 것은 그것을 쓴다.
- 서비스도 한 대씩 띄운다. 새 버전을 배포하는 동안만 두 대가 된다.
- 밖에는 `web`과 `auth`만 연다. `auth`는 브라우저가 로그인하며 쓰는 주소만 연다. `api-gateway`는 `web`만 부른다.
- DB, RabbitMQ, Redis에는 쓰는 서비스만 접속하게 막는다(NetworkPolicy). 서비스마다 자기 Secret만 읽는다.
- 서비스는 root가 아닌 사용자로 실행하고, 임시 폴더 말고는 파일을 쓰지 못한다.

**Go 서비스의 DB 변경**

- 변경 파일을 서비스 이미지에 넣는다. 켜지기 전에 그 파일을 꺼내 Flyway 공식 이미지로 적용한다. 배포 설정에 파일을 따로 넣으면 이미지보다 먼저 적용될 수 있다.

**메모리**

- 모든 컨테이너에 요청과 제한을 적는다. Java는 제한의 절반까지만 힙으로 쓴다. 나머지는 클래스, 스레드가 쓴다.
- RabbitMQ와 Redis는 제한에 닿아 꺼지기 전에 스스로 멈추거나 비우게 한도를 따로 준다.

**검사**

- PR마다 Compose로 띄워 서비스와 DB 경계를 보고, 같은 이미지를 k3d에 올려 전체 E2E를 돌린다. 개발할 때는 Compose를 쓰므로 둘 다 본다.

## 잰 값

운영과 같은 크기(CPU 1개, 메모리 6GB인 k3s 두 대)로 2026-12-24에 쟀다. x86 컴퓨터에서 k3d로 띄웠고, 데이터는 E2E가 넣는 만큼이다. **실제 데이터와 ARM 서버에서는 아직 재지 않았다.**

| 무엇                      | 가장 많이 쓴 메모리 | 제한   |
| ------------------------- | ------------------- | ------ |
| `analysis`                | 363MB               | 512MB  |
| `auth`                    | 326MB               | 512MB  |
| `api-gateway`             | 262MB               | 448MB  |
| `web`                     | 194MB               | 448MB  |
| `postgres`                | 154MB               | 1024MB |
| `rabbitmq`                | 124MB               | 512MB  |
| `redis`                   | 6MB                 | 160MB  |
| `insight`                 | 9MB                 | 512MB  |
| `market-data`             | 9MB                 | 384MB  |
| `trend-data`              | 7MB                 | 256MB  |
| 서버 두 대 합계(k3s 포함) | 3.2GB               | 12GB   |

- 전체를 새로 켜서 모두 준비될 때까지 2분 10초 걸렸다.
- 전체 E2E 24개를 돌리는 동안 12초마다 잰 값 중 가장 큰 것이다. 짧게 치솟은 것은 놓쳤을 수 있다.
- 전 종목을 계산할 때 `insight`는 121MB까지 썼다([ADR-0031](./0031-discovery-details.md)).

## 이유

- 로컬, 검사, 운영이 같은 이미지와 설정을 쓰면 검사에서 통과한 것이 그대로 배포된다.
- RabbitMQ를 만든 곳은 쿠버네티스 설치 방법으로 [오퍼레이터](https://github.com/rabbitmq/cluster-operator)를 준다. 한 대를 띄우려고 관리 프로그램을 하나 더 두게 된다. 널리 쓰던 Bitnami의 Helm 차트는 2025년에 [무료 이미지가 크게 줄었다](https://www.docker.com/blog/broadcoms-new-bitnami-restrictions-migrate-easily-with-docker/).

## 고르지 않은 것

- PostgreSQL 오퍼레이터: 백업까지 맡아 주지만 한 대에는 크다. 백업 방법은 6-B에서 정한다
- 검사에서 Compose 빼기: 빠르지만 개발 환경이 깨진 것을 놓친다

## 결과와 주의할 점

- DB와 RabbitMQ의 데이터는 띄운 서버의 디스크에 있다. 그 서버가 멈추면 다른 서버로 옮겨 가지 않는다. 6-B의 백업이 필요하다.
- Redis는 디스크에 남기지 않는다. 다시 켜지면 모두 로그아웃된다.
- `postgres`의 Secret에는 서비스 5개의 DB 비밀번호가 모두 있다. 계정을 만드는 데 필요하다.
- DB나 RabbitMQ의 비밀번호는 접속 주소에 그대로 들어가므로 영문자와 숫자로만 만든다.
- 비밀번호를 바꾸려면 Secret과 함께 DB의 계정도 바꿔야 한다. `init.sh`는 처음 한 번만 실행된다.
