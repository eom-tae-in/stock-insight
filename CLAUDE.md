# Claude Code 개발 지침

이 문서는 StockInsight 저장소에서 AI 작업 시 참고하는 최소 기준 문서다.

## 프로젝트 요약

- StockInsight는 검색 관심도와 주가를 비교하는 공개 웹 서비스이며, 새 구조로 다시 만드는 중이다.
- 새 제품의 기준은 `docs/PRD.md`와 `docs/adr/`이다. 이 저장소의 코드는 아직 옛 구조
  (Next.js, Supabase, `/api/pytrends`)이고 `docs/TRD.md`가 설명한다.
- 모든 GitHub CI/CD와 배포 설정은 사용자 요청으로 제거됐다.
  명시적인 새 요청 없이 워크플로를 만들거나 GitHub Actions를 활성화하지 않는다.
  새 저장소의 자동 검사는 로드맵 2단계에서 추가하기로 정했다(ADR-0019).

## 문서 우선순위

새로 만드는 것:

1. `docs/adr/`
2. `docs/PRD.md`
3. `docs/UI_SPEC.md`
4. `docs/PERSONAS.md`
5. `docs/ROADMAP.md`

옛 코드를 고칠 때는 `docs/TRD.md`와 `docs/API_CONVENTIONS.md`를 본다.
"대체됨"이라고 표시한 문서는 새로 만드는 것의 근거로 쓰지 않는다.

## 작업 원칙

- 계획과 현재 동작을 구분해서 적는다. 만들지 않은 것을 되는 것처럼 쓰지 않는다.
- 결정을 바꾸면 새 ADR을 쓰고 PRD와 화면 명세를 함께 고친다.
- 옛 코드에서는 보호 API는 401 JSON, 보호 페이지는 로그인 리다이렉트 규칙을 유지한다.

## 품질 게이트

기본 확인:

```bash
npm run typecheck
npm run lint
npm run build
```

빠른 통합 확인:

```bash
npm run check
```

## 수정 시 같이 봐야 하는 것

- 제품 흐름이나 한도 변경 시 `docs/PRD.md`와 관련 ADR
- 화면 변경 시 `docs/UI_SPEC.md`
- 서비스 구조나 데이터 흐름 변경 시 `docs/architecture/OVERVIEW.md`
- 작업 순서 변경 시 `docs/ROADMAP.md`
- 실행 방법이나 환경 변수 변경 시 `README.md`
- 옛 API 변경 시 `docs/API_CONVENTIONS.md`
