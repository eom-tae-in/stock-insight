/** 서버를 켤 때 환경 변수를 확인한다. 빠졌으면 요청을 받기 전에 멈춘다. */
export async function register() {
  const { oidcConfig } = await import('@/server/oidc/config')
  oidcConfig()
}
