/**
 * 브라우저가 우리 화면에서 실행하고 부를 수 있는 것을 정한다(ADR-0036).
 * 스크립트는 요청마다 새로 만든 nonce가 붙은 것만 실행한다. 차트와 알림이 style 속성을 쓰므로 스타일만 느슨하다.
 */
export function contentSecurityPolicy(nonce: string): string {
  const issuer = process.env.OIDC_ISSUER
  // 로그아웃 폼은 auth를 거쳐 돌아온다. 브라우저는 옮겨 간 주소도 form-action으로 확인한다.
  const auth =
    issuer && URL.canParse(issuer) ? ` ${new URL(issuer).origin}` : ''
  // 개발 서버만 eval로 코드를 바꿔 끼운다.
  const dev = process.env.NODE_ENV === 'development' ? " 'unsafe-eval'" : ''
  return [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' 'strict-dynamic'${dev}`,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob:",
    "object-src 'none'",
    "base-uri 'none'",
    "frame-ancestors 'none'",
    `form-action 'self'${auth}`,
  ].join('; ')
}
