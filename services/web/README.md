# web

화면과 브라우저 세션을 맡는다. Next.js(App Router)로 만든다.

## 다른 서비스와의 관계

- 데이터는 `api-gateway`로만 주고받는다. 브라우저가 `/api/v1/…`을 부르면 세션의 토큰을 붙여 넘긴다.
- 로그인은 `auth`에 맡긴다. 순서는 [로그인 길라잡이](../../docs/LOGIN_GUIDE.md)에 있다.
- 세션은 Redis에 둔다.

## 실행

전체를 한 번에 띄우는 것이 가장 쉽다([로컬 실행](../../infra/local/README.md)). 이 서비스만 고치며 볼 때는 다른 서비스를 띄운 뒤 이 폴더에서 실행한다. Node.js 24 이상을 쓴다.

```bash
npm ci
cp .env.example .env.local   # 값을 채운다. 커밋하지 않는다
npm run dev
```

| 환경 변수                                             | 내용                                                                                            |
| ----------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `WEB_ORIGIN`                                          | 브라우저가 이 서비스를 여는 주소                                                                |
| `OIDC_ISSUER`                                         | 브라우저가 `auth`를 여는 주소                                                                   |
| `OIDC_INTERNAL_URL`                                   | 서버끼리 `auth`를 부를 주소. 없으면 `OIDC_ISSUER`로 부른다                                      |
| `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`                | `web`과 `auth`에 정한 비밀값                                                                    |
| `ANALYSIS_GATEWAY_URL`                                | `api-gateway`의 주소                                                                            |
| `WEB_SESSION_REDIS_URL`, `WEB_SESSION_ENCRYPTION_KEY` | 세션을 둘 Redis와 세션을 잠그는 열쇠(16진수 64자리)                                             |
| `WEB_CONTACT_EMAIL`                                   | 약관에 보일 문의 주소. 없으면 정하지 않았다고 보여 준다                                         |
| `OIDC_ALLOW_LOCAL_HTTP`                               | `true`면 localhost에서 http를 허용한다                                                          |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`                  | 요청 추적을 보낼 주소. 없으면 보내지 않는다([ADR-0040](../../docs/adr/0040-request-tracing.md)) |
| `OTEL_TRACES_SAMPLER_ARG`                             | `/api/` 요청 가운데 추적을 남길 비율. 기본은 `0`                                                |

빌드할 때는 환경 변수가 필요 없다.

## 검사

| 명령              | 확인하는 것                                               |
| ----------------- | --------------------------------------------------------- |
| `npm run check`   | 타입, 린트, 단위 검사. `redis-server` 필요                |
| `npm run build`   | 운영 빌드                                                 |
| `npm run gen:api` | 약속서로 `src/server/api/`를 다시 만든다. 결과를 커밋한다 |

브라우저 검사는 [`e2e`](../../e2e/README.md)에 있다.

## 폴더

| 폴더             | 내용                                                   |
| ---------------- | ------------------------------------------------------ |
| `src/app`        | 페이지와 `/api`. 로그인한 뒤의 페이지는 `(app)`에 있다 |
| `src/server`     | 세션, 로그인, `api-gateway` 연결, 생성한 API 타입      |
| `src/lib`        | API 부르기, 문장과 숫자 표시, 기간                     |
| `src/components` | 화면. `ui`는 공통 부품, `chart`는 차트                 |
| `tests/fixtures` | 단위 검사가 쓰는 가짜 로그인 서버와 Redis              |

화면의 기준은 [화면 명세](../../docs/UI_SPEC.md), 만들며 정한 것은 [ADR-0032](../../docs/adr/0032-web-screen-details.md)에 있다. 밖의 스크립트, 이미지, 글꼴을 더하면 브라우저가 막으므로 `src/server/csp.ts`를 함께 고친다([ADR-0036](../../docs/adr/0036-security-review.md)).
