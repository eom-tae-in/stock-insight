# web

화면과 브라우저 세션을 맡는다. **지금은 옛 앱(Next.js + Supabase)이 들어 있다.** 로드맵 5-A에서 새 화면으로 바꾸고 옛 코드를 지운다.

## 다른 서비스와의 관계

- 새 구조에서는 `api-gateway`로만 데이터를 받고, 로그인은 `auth`에 맡긴다.
- 지금의 옛 앱은 다른 서비스를 쓰지 않고 Supabase, Upstash Redis, Yahoo Finance에 직접 연결한다.
- `WEB_AUTH_MODE=oidc`로 켜면 `auth`로 로그인한다(`src/server/oidc/`). 로그인한 뒤 볼 수 있는 화면은 아직 `/trends-jobs`뿐이고, 옛 저장 API는 501을 준다. 순서는 [로그인 길라잡이](../../docs/LOGIN_GUIDE.md)에 있다.

## 실행

Node.js 24 이상을 쓴다. 이 폴더에서 실행한다.

```bash
npm ci
cp .env.example .env.local   # 실제 값 입력. 커밋하지 않는다
npm run dev
```

필요한 값은 `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY`이고, 빌드할 때는 `PYTRENDS_INTERNAL_SECRET`도 필요하다. Google 관심도를 받던 Python 함수는 지웠으므로 **관심도 새로 조회는 동작하지 않는다.** 새 관심도 수집은 `trend-data`가 맡는다.

`WEB_AUTH_MODE=oidc`일 때 필요한 값은 아래와 같다.

| 환경 변수                                             | 내용                                                       |
| ----------------------------------------------------- | ---------------------------------------------------------- |
| `WEB_ORIGIN`                                          | 브라우저가 이 서비스를 여는 주소                           |
| `OIDC_ISSUER`                                         | 브라우저가 `auth`를 여는 주소                              |
| `OIDC_INTERNAL_URL`                                   | 서버끼리 `auth`를 부를 주소. 없으면 `OIDC_ISSUER`로 부른다 |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`                | `web`과 `auth`에 정한 비밀값                               |
| `ANALYSIS_GATEWAY_URL`                                | `api-gateway`의 주소                                       |
| `WEB_SESSION_REDIS_URL`, `WEB_SESSION_ENCRYPTION_KEY` | 세션을 둘 Redis와 세션을 잠그는 열쇠(16진수 64자리)        |
| `OIDC_ALLOW_LOCAL_HTTP`                               | `true`면 localhost에서 http를 허용한다                     |

## 검사

| 명령                       | 확인하는 것                                               |
| -------------------------- | --------------------------------------------------------- |
| `npm run check`            | 타입, 린트, 단위 검사. `redis-server` 필요                |
| `npm run build`            | 운영 빌드                                                 |
| `npm run test:integration` | DB 통합 검사. Docker 필요                                 |
| `npm run test:e2e`         | 옛 앱의 브라우저 검사. 계정 필요                          |
| `npm run gen:api`          | 약속서로 `src/server/api/`를 다시 만든다. 결과를 커밋한다 |
| `npm run test:web-oidc`    | 가짜 로그인 서버와 Redis로 확인하는 OIDC 세션 검사        |

`test:web-oidc`는 먼저 `WEB_AUTH_MODE=oidc npm run build`로 만든 빌드가 있어야 한다. 모드가 빌드할 때 정해지기 때문이다. Redis와 Chrome도 필요하다.

포맷은 저장소 맨 위에서 `npm run format:check`로 검사한다.

## 폴더

- `src/`, `public/`, `tests/`: 옛 앱의 화면, 서버 기능, 검사
- `migrations/`: 옛 Supabase DB의 변경 기록

옛 코드의 설명은 [docs/legacy](../../docs/legacy/README.md), 새 화면의 기준은 [화면 명세](../../docs/UI_SPEC.md)에 있다.
