import * as oidc from 'openid-client'
import { z } from 'zod'
import { tracedFetch } from '../tracing'
import { oidcConfig, OidcError, type SocialProvider } from './config'

export const flowSchema = z
  .object({
    state: z.string(),
    nonce: z.string(),
    verifier: z.string(),
    next: z.string(),
  })
  .readonly()
export type LoginFlow = z.infer<typeof flowSchema>
export const tokenSchema = z
  .object({
    issuer: z.string(),
    subject: z.string().min(1),
    accessToken: z.string().min(1),
    refreshToken: z.string().min(1),
    idToken: z.string().min(1),
    accessExpiresAt: z.number(),
  })
  .readonly()
export type AuthTokens = z.infer<typeof tokenSchema>

// 토큰과 공개키는 서버끼리 주고받는다. 컨테이너 안에서는 브라우저가 쓰는 주소로 auth에 닿지 못할 수 있다.
const fetchFromAuth: oidc.CustomFetch = (url, options) => {
  const { issuer, issuerInternal } = oidcConfig()
  const target = new URL(url)
  if (issuerInternal && target.origin === new URL(issuer).origin) {
    const internal = new URL(issuerInternal)
    target.protocol = internal.protocol
    target.host = internal.host
  }
  return tracedFetch(target, options as RequestInit)
}

let discovery: Promise<oidc.Configuration> | undefined
async function provider(): Promise<oidc.Configuration> {
  if (!discovery) {
    const config = oidcConfig()
    discovery = oidc
      .discovery(
        new URL(config.issuer),
        config.clientId,
        undefined,
        oidc.ClientSecretBasic(config.clientSecret),
        {
          // 갱신을 기다리다 먼저 끊으면 auth는 토큰을 바꿨는데 여기는 받지 못해 로그아웃된다(ADR-0039).
          // 갱신을 잠그는 시간(store.ts의 30초)보다는 짧아야 한다.
          timeout: 20,
          [oidc.customFetch]: fetchFromAuth,
          execute:
            config.allowLocalHttp && new URL(config.issuer).protocol === 'http:'
              ? [oidc.allowInsecureRequests]
              : [],
        }
      )
      .then(configuration => {
        oidc.enableNonRepudiationChecks(configuration)
        return configuration
      })
      .catch((error: unknown) => {
        discovery = undefined
        throw error
      })
  }
  return discovery
}

export async function authorizationUrl(
  flow: LoginFlow,
  socialProvider: SocialProvider
): Promise<URL> {
  return oidc.buildAuthorizationUrl(await provider(), {
    redirect_uri: `${new URL(oidcConfig().origin).origin}/api/auth/oidc/callback`,
    scope: 'openid',
    provider: socialProvider,
    state: flow.state,
    nonce: flow.nonce,
    code_challenge: await oidc.calculatePKCECodeChallenge(flow.verifier),
    code_challenge_method: 'S256',
  })
}

type TokenResponse = Awaited<ReturnType<typeof oidc.authorizationCodeGrant>>
function tokensFrom(
  response: TokenResponse,
  previous?: AuthTokens
): AuthTokens {
  const claims = response.claims()
  if (!previous && !claims) throw new OidcError('ID_TOKEN_REQUIRED', 401)
  if (
    previous &&
    claims &&
    (claims.sub !== previous.subject || claims.iss !== previous.issuer)
  ) {
    throw new OidcError('SESSION_IDENTITY_CHANGED', 401)
  }
  return tokenSchema.parse({
    issuer: claims?.iss ?? previous?.issuer,
    subject: claims?.sub ?? previous?.subject,
    accessToken: response.access_token,
    refreshToken: response.refresh_token ?? previous?.refreshToken,
    idToken: response.id_token ?? previous?.idToken,
    accessExpiresAt: Date.now() + (response.expires_in ?? 0) * 1000,
  })
}

export async function exchangeCode(
  url: URL,
  flow: LoginFlow
): Promise<AuthTokens> {
  const tokens = await oidc.authorizationCodeGrant(await provider(), url, {
    pkceCodeVerifier: flow.verifier,
    expectedState: flow.state,
    expectedNonce: flow.nonce,
    idTokenExpected: true,
  })
  return tokensFrom(tokens)
}

export async function refreshTokens(
  previous: AuthTokens
): Promise<AuthTokens | null> {
  try {
    return tokensFrom(
      await oidc.refreshTokenGrant(await provider(), previous.refreshToken),
      previous
    )
  } catch (error: unknown) {
    if (
      error instanceof oidc.ResponseBodyError &&
      error.error === 'invalid_grant'
    )
      return null
    throw error
  }
}

/** 이 로그인에서 나온 refresh 토큰을 끊는다. 이미 끊긴 토큰이어도 성공이다. */
export async function revokeTokens(tokens: AuthTokens): Promise<void> {
  await oidc.tokenRevocation(await provider(), tokens.refreshToken, {
    token_type_hint: 'refresh_token',
  })
}

export async function logoutUrl(tokens: AuthTokens): Promise<URL> {
  return oidc.buildEndSessionUrl(await provider(), {
    id_token_hint: tokens.idToken,
    post_logout_redirect_uri: `${new URL(oidcConfig().origin).origin}/`,
  })
}
