import ky from 'ky'
import { z } from 'zod'
import type { components } from './api/auth'
import { oidcConfig, socialProviderSchema } from './oidc/config'

type Account = components['schemas']['Account']

const accountSchema = z.object({
  user_id: z.uuid(),
  provider: socialProviderSchema,
  email: z.string().nullable(),
  created_at: z.string(),
}) satisfies z.ZodType<Account>

const PROVIDER_NAMES: Readonly<Record<Account['provider'], string>> = {
  google: 'Google',
  kakao: '카카오',
  naver: '네이버',
}

/** 화면에 보여 줄 이름. 토큰에는 이름도 이메일도 없어 내 계정 API에서 받는다. */
export async function accountName(accessToken: string): Promise<string> {
  const response = await ky(new URL('/api/v1/account', oidcConfig().gateway), {
    headers: { Authorization: `Bearer ${accessToken}` },
    timeout: 5000,
    retry: 0,
    redirect: 'error',
  }).json()
  const account = accountSchema.parse(response)
  return account.email ?? `${PROVIDER_NAMES[account.provider]} 계정`
}
