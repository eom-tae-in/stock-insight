# StockInsight 작업 규칙

이 저장소에서 작업할 때 따르는 기준이다. 규칙의 원본은 이 파일 하나이고, `CLAUDE.md`는 이 파일을 불러온다.

## 지금 상태

- 검색 관심도와 주가를 비교하는 공개 웹 서비스를 **새 구조로 다시 만드는 중**이다. 새 구조는 2026-12-23에 사용자가 확정했다.
- 서비스 7개는 모두 이 저장소의 `services/<이름>/`에 만든다(ADR-0024). 조직이나 새 저장소를 만들지 않는다. 서비스마다 `AGENTS.md`와 `README.md`가 있고, 의존성과 검사 명령도 따로다.
- 옛 앱(Next.js + Supabase)의 코드는 2026-12-24에 모두 지웠다. 필요하면 커밋 `b4557a8`에서 본다. 운영 중인 옛 데모는 `prod` 브랜치에만 있다.
- `web`은 새 화면이고 `api-gateway`로만 데이터를 받는다. 아직 없는 화면은 로드맵 5-B에 있다. `market-data`는 주가를, `trend-data`는 관심도를 모으고, `analysis`는 보관함과 한도를 맡고, `insight`는 관계를 계산하고 찾는다.
- 어디까지 했고 다음이 무엇인지는 `docs/ROADMAP.md`에만 적는다.

## 시작하는 순서

1. `docs/ROADMAP.md`에서 맡은 작업, 시작 조건, 완료 기준을 찾는다.
2. 그 작업의 "먼저 읽을 것"에 적힌 문서만 읽는다. 문서를 한꺼번에 모두 읽지 않는다.
3. 이슈와 브랜치를 만들고 시작한다.
4. 끝나면 확인한 근거를 PR에 적고, 같은 PR에서 로드맵의 상태를 고친다.

## 어떤 문서를 따르나

문서끼리 다르면 위에 있는 것을 따르고, 어긋난 문서를 고친다.

1. `docs/adr/` 결정과 이유
2. `docs/PRD.md` 무엇을 만드는지
3. `docs/UI_SPEC.md` 화면 규칙
4. `docs/PERSONAS.md` 누구를 위한 것인지

- 그림은 `docs/architecture/OVERVIEW.md`, 순서는 `docs/ROADMAP.md`, 색과 글꼴은 `DESIGN.md`를 본다.
- "대체됨"이라고 표시한 문서는 이유를 알고 싶을 때만 본다.

## 작업 원칙

- 계획과 현재 동작을 구분해서 적는다. 만들지 않은 것을 되는 것처럼 쓰지 않는다.
- 결정을 바꾸면 새 ADR을 쓰고 PRD와 화면 명세를 함께 고친다.
- 사용자가 꼭 정해야 하거나 페르소나의 필요로도 고르기 어려울 때만 묻는다. 묻는 이유를 먼저 한 줄로 적고 객관식으로 묻는다.
- 다른 서비스의 코드와 DB를 직접 쓰지 않는다. 데이터는 REST나 이벤트로 받고, 같은 코드가 필요하면 조금 복사한다.
- 기존 Supabase 계정과 데이터는 옮기지 않는다. 접근 제어를 조용히 빼지 않는다.
- 옛 TypeScript 계산 결과가 Java와 Go 계산의 비교 기준이다. 빈 값과 주 경계만 ADR-0009를 따른다.
- 로그인하지 않으면 `web`의 API는 401 JSON을 주고, 페이지는 로그인으로 보낸다.
- 운영 DB 변경, 유료 클라우드 생성, DNS 변경은 그 작업에 대한 명시적 승인 없이 하지 않는다.

함께 고칠 문서:

| 바꾼 것                  | 고칠 문서                                                          |
| ------------------------ | ------------------------------------------------------------------ |
| 제품 흐름, 한도          | `docs/PRD.md`와 관련 ADR                                           |
| 화면                     | `docs/UI_SPEC.md`                                                  |
| 서비스 구조, 데이터 흐름 | `docs/architecture/OVERVIEW.md`                                    |
| 작업 순서, 진행 상태     | `docs/ROADMAP.md`                                                  |
| 실행 방법, 환경 변수     | `README.md`                                                        |
| 배포 설정                | `deploy/README.md`                                                 |
| API, 이벤트              | `contracts/`와 그 README                                           |
| 공통 작업 규칙           | 이 파일                                                            |
| 서비스별 작업 규칙       | `services/<이름>/AGENTS.md`. 틀은 `docs/SERVICE_GUIDE_TEMPLATE.md` |

## GitHub

자세한 규칙은 `docs/GITHUB_WORKFLOW.md`에 있다. 아래는 꼭 지킬 것이다.

- **작업자는 사용자 계정으로만 남긴다.** 커밋 작성자와 커미터는 `eom-tae-in`이다. AI 도구의 공동 작업자 줄, 세션 링크, 생성 표시, 도구 이름을 넣은 브랜치를 커밋, 이슈, PR, 댓글, 문서에 남기지 않는다. 도구가 자동으로 붙이는 환경이면 올리지 말고 먼저 알린다. 이 규칙은 작업자 표시에 관한 것이다. `CLAUDE.md` 파일과 제품이 쓰는 LLM 설명(ADR-0014)은 그대로 둔다.
- 브랜치를 만들기 전에 이슈를 만들고 `feat/<이슈번호>/<짧은-작업명>`을 쓴다. PR 대상은 `dev`다. 2026-12-23까지 `develop`이던 브랜치다.
- 구현과 필요한 검증이 끝나면 추가 확인 없이 PR을 만들고 `Closes #<이슈번호>`를 넣는다. PR을 만든 것만으로 이슈를 닫거나, 끝나지 않은 일을 완료로 적지 않는다.
- 이슈와 PR에 담당자와 목적에 맞는 라벨을 지정한다. 담당자가 따로 없으면 현재 GitHub 계정이다. 맞는 라벨이 없으면 뜻이 분명한 라벨을 만들고, 진행 중인 작업에 빠진 것도 채운다.
- 제목과 본문은 한글로 쓴다. 본문에는 문제, 변경 범위, 검증 결과, 남은 일을 확인한 사실로 적는다.

| 대상             | 형식                                         | 예시                           |
| ---------------- | -------------------------------------------- | ------------------------------ |
| 개발 커밋        | `type: 한글 요약`                            | `feat: 게시판 기능 구현`       |
| 이슈와 PR        | `[TYPE] 한글 요약`                           | `[CHORE] 배포 연결 제거`       |
| squash 병합 커밋 | `[TYPE] 한글 요약 (#PR번호)`. PR 제목 그대로 | `[CHORE] 배포 연결 제거 (#23)` |

- type은 feat, fix, chore, docs, test, refactor 등이고 이슈와 PR의 TYPE은 FEATURE, FIX, CHORE, DOCS, TEST, REFACTOR 등이다.
- PR을 직접 검토하고 필요한 검사를 통과하면 **묻지 않고 `dev`에 병합한 뒤 결과를 알린다**(사용자 결정 2026-12-23). `prod` 병합과 배포, 병합되지 않은 브랜치나 이력 삭제, 비용이 드는 일은 먼저 승인받는다.
- PR이 병합되면 그 작업 브랜치를 원격과 로컬에서 묻지 않고 지운다(사용자 결정 2026-12-23). `dev`와 `prod`는 지우지 않고, `prod`를 보내는 쪽으로 하는 PR은 만들지 않는다(병합 때 자동으로 지워질 수 있음).
- 병합은 squash로만 하고 검사를 우회하지 않는다. 병합할 때 제목과 한글 본문을 직접 지정한다.
- 비밀값과 로컬 프롬프트를 커밋하지 않는다. 로컬 `scripts/`는 커밋하지 않는다.
- worktree는 `.worktrees/` 아래에 만들고 병합 뒤 지운다.
- PR마다 `.github/workflows/ci.yml`이 전체를 검사하고, `all-checks`가 통과해야 `dev`에 병합된다(ADR-0025). 검사를 빼거나 건너뛰게 바꾸지 않는다. 워크플로에 검사를 더하면 `all-checks`의 `needs`에도 더한다.

## 검증

폴더마다 의존성을 따로 설치하고 그 폴더에서 검사한다.

| 폴더                                                              | 명령                                                                                                                                 |
| ----------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| 맨 위                                                             | `npm run format:check` (전체 포맷)                                                                                                   |
| `services/web`                                                    | `npm run check`, `npm run build`                                                                                                     |
| `services/api-gateway`, `services/auth`, `services/analysis`      | `./gradlew --no-daemon build`, `./gradlew --no-daemon integrationTest`(Docker)                                                       |
| `services/market-data`, `services/trend-data`, `services/insight` | `go test ./...`, `go test -tags integration ./...`(Docker)                                                                           |
| 맨 위 (경계)                                                      | `node .github/checks/boundaries.mjs`, `node --test .github/checks/*.test.mjs`                                                        |
| `infra/tofu/server`                                               | `tofu init -backend=false`, `tofu validate`, `tofu test` ([방법](./infra/tofu/README.md))                                            |
| `infra/tofu/grafana`                                              | `tofu init -backend=false`, `tofu validate`. 알림까지 보려면 k3d를 띄우고 `deploy/monitoring-check/run.sh`(Docker)                   |
| `infra/local`                                                     | `docker compose -f infra/local/compose.yaml up --build --wait` 뒤 `infra/local/check.sh`(Docker)                                     |
| `deploy`                                                          | `kubectl kustomize deploy/overlays/prod \| node .github/checks/manifests.mjs prod`, k3d로 띄우기([방법](./deploy/README.md), Docker) |
| `e2e`                                                             | 전체를 띄운 뒤 `npm test` ([방법](./e2e/README.md))                                                                                  |
| `load`                                                            | 부하 시험. PR마다 돌리지 않고 화면의 요청이나 조회를 크게 바꿨을 때 ([방법](./load/README.md), Docker)                               |
| `contracts`                                                       | `npm run check`, `npm run lint:openapi`                                                                                              |

- 바꾼 것에 필요한 검사만 돌린다. 문서만 바꿨으면 `npm run format:check`로 충분하다. 빌드에 필요한 환경 변수와 나머지 명령은 각 폴더의 README에 있다.
- 처음 실행이 실패하면 원인을 찾아 최소한으로 고치고 최대 2번 다시 시도한다. 그래도 실패하면 멈추고 명령, 시도별 실패, 확인한 원인과 추측, 고친 것, 남은 오류, 다음 방법을 보고한다.
- 명령 이름을 바꾸거나 검사를 쪼개 실패 횟수를 숨기지 않는다. 원인을 찾으려고 읽거나 재는 것은 시도로 세지 않는다. 사용자가 재개를 지시하면 횟수는 0부터 다시 세고 이전 기록은 남긴다.
- 근거 없는 반복 실행, 검사 완화, 가짜 자격 증명은 금지한다. 통과, 실패, 보류를 구분해서 적는다.
- 가짜 데이터로만 통과한 것을 실제로 동작한다고 적지 않는다.

사용자가 미뤄 둔 검사:

- 사용자 PC의 Docker 복구는 새 지시가 있을 때까지 다시 시도하지 않는다(2026-10-08). 그 때문에 못 한 DB, 메시지, 로그인 실행 검사는 보류로 적고, 확인할 내용은 후속 작업으로 남긴다. 컴파일, 린트, 타입, 단위, 계약 검사는 그대로 한다.

## 멈추는 기준

- 위의 재시도 2회가 모두 실패했을 때
- 도구가 알려 준 컨텍스트 사용량이 55% 이상일 때. 새 작업을 시작하지 않고 상태, 바뀐 파일, 이슈와 PR, 검증 근거, 남은 문제, 다음 작업을 적은 뒤, 직접 띄운 서버와 브라우저를 정리하고 멈춘다. 사용량을 알 수 없으면 "확인 불가"로 적고 수치를 지어내지 않는다.

그 외에는 승인된 범위를 계속 진행한다. 한 단계가 끝났다는 이유만으로 확인을 요구하거나 멈추지 않는다. 커밋하지 않은 파일과 병합하지 않은 PR은 그대로 보고한다.
